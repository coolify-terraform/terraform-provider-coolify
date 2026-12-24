package validate

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// dockerBuildOptionsMaxLen matches App\Support\DockerBuildOptions::MAX_LENGTH.
const dockerBuildOptionsMaxLen = 2000

// dockerBuildOptionNeedsValue is Coolify's accepted docker build options.
// True means the option takes a value. False is a switch (--pull or --pull=false).
var dockerBuildOptionNeedsValue = map[string]bool{
	"--add-host":        true,
	"--build-arg":       true,
	"--cache-from":      true,
	"--cache-to":        true,
	"--label":           true,
	"--no-cache-filter": true,
	"--platform":        true,
	"--pull":            false,
	"--shm-size":        true,
	"--ulimit":          true,
}

const dockerBuildOptionList = "--add-host, --build-arg, --cache-from, --cache-to, --label, --no-cache-filter, --platform, --pull, --shm-size, --ulimit"

var dockerBuildPlaceholders = map[string]struct{}{
	"COOLIFY_BRANCH":        {},
	"COOLIFY_RESOURCE_UUID": {},
	"SOURCE_COMMIT":         {},
}

const dockerBuildPlaceholderList = "{{COOLIFY_BRANCH}}, {{COOLIFY_RESOURCE_UUID}}, {{SOURCE_COMMIT}}"

var dockerBuildPlaceholderPattern = regexp.MustCompile(`\{\{([^}]*)\}\}`)

// DockerBuildOptions returns a string validator for Coolify's
// custom_docker_build_options (ValidDockerBuildOptions on Coolify >= v4.8.0).
func DockerBuildOptions() validator.String {
	return dockerBuildOptionsValidator{}
}

type dockerBuildOptionsValidator struct{}

func (v dockerBuildOptionsValidator) Description(_ context.Context) string {
	return "must be Coolify docker build options (" + dockerBuildOptionList + "); placeholders " + dockerBuildPlaceholderList
}

func (v dockerBuildOptionsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v dockerBuildOptionsValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if message := dockerBuildOptionsMessage(req.ConfigValue.ValueString()); message != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Docker Build Options", message)
	}
}

// dockerBuildOptionsMessage reports why options are rejected. An empty
// string means Coolify would accept them, including an empty value.
func dockerBuildOptionsMessage(options string) string {
	options = strings.TrimSpace(options)
	if options == "" {
		return ""
	}
	if len(options) > dockerBuildOptionsMaxLen {
		return "The custom Docker build options must not be longer than 2000 characters."
	}
	cleaned := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(options)
	for i := 0; i < len(cleaned); i++ {
		if cleaned[i] < 0x20 || cleaned[i] == 0x7f {
			return "The custom Docker build options must not contain control characters."
		}
	}
	for _, match := range dockerBuildPlaceholderPattern.FindAllStringSubmatch(options, -1) {
		if _, ok := dockerBuildPlaceholders[match[1]]; !ok {
			return fmt.Sprintf("Unknown placeholder {{%s}}. Use one of: %s.", match[1], dockerBuildPlaceholderList)
		}
	}
	words, message := splitDockerBuildWords(options)
	if message != "" {
		return message
	}
	return dockerBuildWordsMessage(words)
}

func dockerBuildWordsMessage(words []string) string {
	for index := 0; index < len(words); index++ {
		word := words[index]
		option, inline, hasInline := splitDockerBuildOption(word)
		if !strings.HasPrefix(option, "--") {
			return fmt.Sprintf("Unexpected argument \"%s\". Each value must follow its option, for example --build-arg KEY=value.", word)
		}
		needsValue, ok := dockerBuildOptionNeedsValue[option]
		if !ok {
			return fmt.Sprintf("The option %s is not supported. Use one of: %s.", option, dockerBuildOptionList)
		}
		if !needsValue {
			if hasInline && inline != "true" && inline != "false" {
				return fmt.Sprintf("The option %s accepts only true or false.", option)
			}
			continue
		}
		value := inline
		if !hasInline {
			if index+1 >= len(words) || strings.HasPrefix(words[index+1], "--") {
				return fmt.Sprintf("The option %s needs a value.", option)
			}
			index++
			value = words[index]
		}
		if value == "" {
			return fmt.Sprintf("The option %s needs a value.", option)
		}
	}
	return ""
}

func splitDockerBuildOption(word string) (option, inline string, hasInline bool) {
	equals := strings.IndexByte(word, '=')
	if equals < 0 {
		return word, "", false
	}
	return word[:equals], word[equals+1:], true
}

func splitDockerBuildWords(text string) ([]string, string) {
	var words []string
	var word []byte
	inWord := false
	raw := []byte(text)
	for position := 0; position < len(raw); position++ {
		character := raw[position]
		if isPHPSpace(character) {
			if inWord {
				words = append(words, string(word))
				word = nil
				inWord = false
			}
			continue
		}
		inWord = true
		var message string
		switch character {
		case '\'':
			position, word, message = takeSingleQuoted(raw, position, word)
		case '"':
			position, word, message = takeDoubleQuoted(raw, position, word)
		case '\\':
			if position+1 < len(raw) {
				position++
			}
			word = append(word, raw[position])
		default:
			word = append(word, character)
		}
		if message != "" {
			return nil, message
		}
	}
	if inWord {
		words = append(words, string(word))
	}
	return words, ""
}

func takeSingleQuoted(raw []byte, position int, word []byte) (int, []byte, string) {
	end := indexByteFrom(raw, '\'', position+1)
	if end < 0 {
		return position, word, "The custom Docker build options have a quote that is not closed."
	}
	return end, append(word, raw[position+1:end]...), ""
}

func takeDoubleQuoted(raw []byte, position int, word []byte) (int, []byte, string) {
	position++
	for position < len(raw) && raw[position] != '"' {
		if raw[position] == '\\' && position+1 < len(raw) && isDoubleQuoteEscape(raw[position+1]) {
			position++
		}
		word = append(word, raw[position])
		position++
	}
	if position >= len(raw) {
		return position, word, "The custom Docker build options have a quote that is not closed."
	}
	return position, word, ""
}

func indexByteFrom(raw []byte, needle byte, start int) int {
	if start >= len(raw) {
		return -1
	}
	for i := start; i < len(raw); i++ {
		if raw[i] == needle {
			return i
		}
	}
	return -1
}

func isDoubleQuoteEscape(character byte) bool {
	return character == '"' || character == '\\' || character == '$' || character == '`'
}

func isPHPSpace(character byte) bool {
	switch character {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	default:
		return false
	}
}

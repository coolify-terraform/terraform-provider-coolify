package validate

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDockerBuildOptionsMessage_Accepts(t *testing.T) {
	t.Parallel()
	accepted := []string{
		"",
		"  \n ",
		"--cache-from type=registry,ref=r/app:cache",
		"--cache-to=type=inline",
		"--pull",
		"--pull=false",
		"--pull=true",
		"--build-arg SHA={{SOURCE_COMMIT}} --label b={{COOLIFY_BRANCH}} --cache-from r/{{COOLIFY_RESOURCE_UUID}}",
		`--label "description=my app"`,
		`--label 'a=$HOME \x'`,
		`--build-arg "A=1; rm -rf /" --label b=$(id)` + "`id`" + `|x&y`,
		`--label "a=it's"`,
		"--pull\n--cache-to type=inline",
		"--add-host api:10.0.0.8 --platform linux/amd64 --shm-size 64m --ulimit nofile=1024:2048 --no-cache-filter app",
	}
	for _, options := range accepted {
		if message := dockerBuildOptionsMessage(options); message != "" {
			t.Errorf("options %q rejected: %s", options, message)
		}
	}
}

func TestDockerBuildOptionsMessage_Rejects(t *testing.T) {
	t.Parallel()
	rejected := []struct {
		options string
		part    string
	}{
		{"--tag evil:latest", "The option --tag is not supported"},
		{"-t evil", `Unexpected argument "-t"`},
		{"--output=type=local,dest=/", "The option --output is not supported"},
		{"./other-context", `Unexpected argument "./other-context"`},
		{"--cache-from", "The option --cache-from needs a value"},
		{"--cache-from --pull", "The option --cache-from needs a value"},
		{"--label=", "The option --label needs a value"},
		{"--pull=always", "The option --pull accepts only true or false"},
		{"--label a={{APP_KEY}}", "Unknown placeholder {{APP_KEY}}"},
		{`--label "a=b`, "quote that is not closed"},
		{"--label a=\x01b", "control characters"},
		{strings.Repeat("--pull ", 300), "must not be longer than 2000 characters"},
	}
	for _, tt := range rejected {
		message := dockerBuildOptionsMessage(tt.options)
		if !strings.Contains(message, tt.part) {
			t.Errorf("options %q message %q, want substring %q", tt.options, message, tt.part)
		}
	}
}

func TestDockerBuildOptions_ValidateString(t *testing.T) {
	t.Parallel()
	v := DockerBuildOptions()
	ctx := context.Background()

	for _, value := range []types.String{
		types.StringNull(),
		types.StringUnknown(),
		types.StringValue("--pull"),
	} {
		resp := validator.StringResponse{}
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: value}, &resp)
		if resp.Diagnostics.HasError() {
			t.Errorf("DockerBuildOptions(%s) unexpected error: %s", value, resp.Diagnostics.Errors()[0].Detail())
		}
	}

	resp := validator.StringResponse{}
	v.ValidateString(ctx, validator.StringRequest{
		ConfigValue: types.StringValue("--tag evil"),
	}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal(`DockerBuildOptions("--tag evil") should be invalid`)
	}
	diag := resp.Diagnostics.Errors()[0]
	if !strings.Contains(diag.Summary(), "not supported") && !strings.Contains(diag.Detail(), "not supported") {
		t.Errorf("summary %q detail %q, want substring %q", diag.Summary(), diag.Detail(), "not supported")
	}
}

package directorymount

import (
	"fmt"
	"strings"
)

const applicationConfigRoot = "/data/coolify/applications"

// phpTrim is PHP trim() / Laravel Str::trim(): space, tab, LF, CR, NUL, and
// vertical tab. It does not strip form feed or Unicode spaces such as NBSP.
// strings.TrimSpace does, and that hides a byte Coolify keeps.
func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\v")
}

// directoryMountPathSafe reports whether fsPath is already the exact string
// Coolify would store and treat as outside this application's workdir.
// DELETE must not run when this returns an error. A path Coolify would
// rewrite, including one TrimSpace would hide, is not safe to POST or DELETE.
func directoryMountPathSafe(applicationUUID, fsPath string) error {
	trimmed := phpTrim(fsPath)
	if trimmed == "" {
		return fmt.Errorf("fs_path is empty")
	}
	if strings.HasPrefix(trimmed, "~") {
		return fmt.Errorf("fs_path starts with ~")
	}
	if strings.Contains(trimmed, ":") {
		return fmt.Errorf("fs_path contains ':'")
	}
	workdir := applicationWorkdir(applicationUUID)
	resolved := resolveDirectoryMountPath(workdir, trimmed)
	normalized, err := normalizeUnixPath(resolved)
	if err != nil {
		return fmt.Errorf("normalize error: %w", err)
	}
	if pathInside(normalized, workdir) {
		return fmt.Errorf("normalized path %s is inside the application workdir", normalized)
	}
	// The configured or live bytes, not the PHP-trimmed form. resolveHostPath
	// stores the normalized path. A leading form feed is not trimmed, so
	// Coolify treats the value as relative and stores it inside the workdir.
	if fsPath != normalized {
		return fmt.Errorf("non-canonical fs_path %q normalizes to %s", fsPath, normalized)
	}
	return nil
}

func applicationWorkdir(applicationUUID string) string {
	return applicationConfigRoot + "/" + applicationUUID
}

// resolveDirectoryMountPath matches LocalFileVolume::resolvedFsPath with no
// preview suffix. An absolute path is unchanged. A relative path is joined
// onto the application workdir.
func resolveDirectoryMountPath(workdir, trimmed string) string {
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "~") {
		return trimmed
	}
	path := strings.TrimPrefix(trimmed, ".")
	path = strings.TrimLeft(path, "/")
	if path == "" {
		return workdir
	}
	return strings.TrimRight(workdir, "/") + "/" + path
}

func pathInside(path, workdir string) bool {
	return path == workdir || strings.HasPrefix(path, workdir+"/")
}

// normalizeUnixPath matches Coolify's helper. Empty segments and "." are
// dropped. ".." pops one segment. An absolute ".." that would leave "/" is
// an error, which Coolify treats as outside and does not rm -rf. This
// resource still refuses to DELETE that path.
func normalizeUnixPath(path string) (string, error) {
	if err := rejectShellMetacharacters(path); err != nil {
		return "", err
	}
	if strings.Contains(path, "\x00") {
		return "", fmt.Errorf("null byte")
	}
	if strings.Contains(path, `\`) {
		return "", fmt.Errorf("backslash")
	}
	absolute := strings.HasPrefix(path, "/")
	var segments []string
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." {
			continue
		}
		next, err := appendUnixSegment(segments, segment, absolute)
		if err != nil {
			return "", err
		}
		segments = next
	}
	normalized := strings.Join(segments, "/")
	if absolute {
		if normalized == "" {
			return "/", nil
		}
		return "/" + normalized, nil
	}
	if normalized == "" {
		return ".", nil
	}
	return normalized, nil
}

func appendUnixSegment(segments []string, segment string, absolute bool) ([]string, error) {
	if segment != ".." {
		return append(segments, segment), nil
	}
	if len(segments) == 0 || segments[len(segments)-1] == ".." {
		if absolute {
			return nil, fmt.Errorf("resolved path escapes /")
		}
		return append(segments, segment), nil
	}
	return segments[:len(segments)-1], nil
}

func rejectShellMetacharacters(path string) error {
	forbidden := []string{"`", "$(", "${", "|", "&", ";", "\n", "\r", "\t", ">", "<"}
	for _, char := range forbidden {
		if strings.Contains(path, char) {
			return fmt.Errorf("shell metacharacter %q", char)
		}
	}
	return nil
}

// containerMountPathSafe rejects a container path Coolify would rewrite on
// create, or a colon the provider did not add. Update does not run
// validateFileMountPath, so a rewritten value would stick and drift.
func containerMountPathSafe(path string) error {
	if path == "" {
		return fmt.Errorf("mount_path is empty")
	}
	// validateFileMountPath trims with PHP trim() before it stores the path.
	// A trailing space would be rewritten and then fail apply.
	if phpTrim(path) != path {
		return fmt.Errorf("mount_path %q is not the path Coolify stores", path)
	}
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("mount_path must start with /")
	}
	if strings.Contains(path, ":") {
		return fmt.Errorf("mount_path must not contain ':'")
	}
	if err := rejectShellMetacharacters(path); err != nil {
		return err
	}
	if strings.Contains(path, "\x00") || strings.Contains(path, `\`) {
		return fmt.Errorf("mount_path contains a null byte or backslash")
	}
	parts := strings.Split(path, "/")
	for i, segment := range parts {
		if i == 0 && segment == "" {
			continue
		}
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("mount_path has an empty, '.', or '..' segment")
		}
	}
	return nil
}

// apiMountPath is the string Coolify stores. read_only is not a JSON key.
func apiMountPath(container string, readOnly bool) string {
	if readOnly {
		return container + ":ro"
	}
	return container
}

// splitAPIMountPath strips exactly one trailing :ro. Any other colon is an
// error. Callers must not RemoveResource for that error.
func splitAPIMountPath(stored string) (container string, readOnly bool, err error) {
	const suffix = ":ro"
	if strings.HasSuffix(stored, suffix) {
		rest := strings.TrimSuffix(stored, suffix)
		if rest != "" && !strings.Contains(rest, ":") {
			return rest, true, nil
		}
	}
	if strings.Contains(stored, ":") {
		return "", false, fmt.Errorf("mount_path %q has a colon that is not a single trailing :ro", stored)
	}
	return stored, false, nil
}

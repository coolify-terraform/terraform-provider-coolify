package directorymount

import (
	"strings"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
)

func TestDirectoryMountPathSafe(t *testing.T) {
	t.Parallel()
	const app = "cccc0001-0001-4000-8000-000000000001"
	workdir := applicationWorkdir(app)
	safe := []string{
		"/srv/acme/assets",
		workdir + "-other",
		"/data/coolify/backups",
	}
	for _, path := range safe {
		if err := directoryMountPathSafe(app, path); err != nil {
			t.Errorf("directoryMountPathSafe(%q) = %v, want nil", path, err)
		}
	}
	unsafe := []struct {
		path string
		want string
	}{
		{path: "  ", want: "empty"},
		{path: "assets", want: "inside"},
		{path: "./assets", want: "inside"},
		{path: "~/assets", want: "~"},
		{path: "/srv/acme:ro", want: "':'"},
		{path: workdir, want: "inside"},
		{path: workdir + "/secrets", want: "inside"},
		{path: "/data/coolify//applications/" + app, want: "inside"},
		{path: "/data/./coolify/applications/" + app, want: "inside"},
		{path: "/srv/../data/coolify/applications/" + app + "/secrets", want: "inside"},
		{path: "/srv/acme//assets", want: "non-canonical"},
		{path: " /srv/acme/assets", want: "non-canonical"},
		{path: "/srv/acme/assets ", want: "non-canonical"},
		{path: "\f/srv/acme/assets", want: "inside"},
		{path: "\u00a0/srv/acme/assets", want: "inside"},
		{path: "/..", want: "normalize error"},
		{path: "/foo/../../etc", want: "normalize error"},
	}
	for _, tc := range unsafe {
		err := directoryMountPathSafe(app, tc.path)
		if err == nil {
			t.Errorf("directoryMountPathSafe(%q) = nil, want %s", tc.path, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("directoryMountPathSafe(%q) = %v, want substring %q", tc.path, err, tc.want)
		}
	}
}

func TestDirectoryMountDeleteRefusal(t *testing.T) {
	t.Parallel()
	const app = "cccc0001-0001-4000-8000-000000000001"
	base := client.ApplicationFileStorage{
		UUID: "dddd0001-0001-4000-8000-000000000001", FsPath: "/srv/acme/assets",
		MountPath: "/app/assets", IsDirectory: true,
	}
	if err := directoryMountDeleteRefusal(app, base); err != nil {
		t.Fatalf("safe row refused: %v", err)
	}
	notDir := base
	notDir.IsDirectory = false
	host := base
	host.IsHostFile = true
	relative := base
	relative.FsPath = "assets"
	inside := base
	inside.FsPath = applicationWorkdir(app) + "/secrets"
	doubleslash := base
	doubleslash.FsPath = "/data/coolify//applications/" + app
	dot := base
	dot.FsPath = "/data/./coolify/applications/" + app
	dots := base
	dots.FsPath = "/srv/../data/coolify/applications/" + app + "/secrets"
	padded := base
	padded.FsPath = " /srv/acme/assets"
	formFeed := base
	formFeed.FsPath = "\f/srv/acme/assets"
	nbsp := base
	nbsp.FsPath = "\u00a0/srv/acme/assets"
	for _, tc := range []struct {
		name string
		row  client.ApplicationFileStorage
		want string
	}{
		{name: "not directory", row: notDir, want: "is_directory"},
		{name: "host file", row: host, want: "is_host_file"},
		{name: "relative", row: relative, want: "inside"},
		{name: "workdir child", row: inside, want: "inside"},
		{name: "double slash", row: doubleslash, want: "inside"},
		{name: "dot segment", row: dot, want: "inside"},
		{name: "dotdot", row: dots, want: "inside"},
		{name: "leading space", row: padded, want: "non-canonical"},
		{name: "leading form feed", row: formFeed, want: "inside"},
		{name: "leading nbsp", row: nbsp, want: "inside"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := directoryMountDeleteRefusal(app, tc.row)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("refusal = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestSplitAPIMountPath(t *testing.T) {
	t.Parallel()
	container, readOnly, err := splitAPIMountPath("/app/assets:ro")
	if err != nil || container != "/app/assets" || !readOnly {
		t.Fatalf("split :ro = %q %v %v", container, readOnly, err)
	}
	container, readOnly, err = splitAPIMountPath("/app/assets")
	if err != nil || container != "/app/assets" || readOnly {
		t.Fatalf("split plain = %q %v %v", container, readOnly, err)
	}
	if _, _, err := splitAPIMountPath("/app/assets:rw"); err == nil {
		t.Fatal("expected colon error")
	}
	if _, _, err := splitAPIMountPath("/app/assets:ro:ro"); err == nil {
		t.Fatal("expected second :ro to fail")
	}
	if err := containerMountPathSafe("/app/assets "); err == nil {
		t.Fatal("trailing space on mount_path was accepted")
	}
	if err := containerMountPathSafe("/app/assets"); err != nil {
		t.Fatal(err)
	}
}

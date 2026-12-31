package directorymount_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	dirAppUUID  = "cccc0001-0001-4000-8000-000000000001"
	dirStorUUID = "dddd0001-0001-4000-8000-000000000001"
	dirFsPath   = "/srv/acme/assets"
	dirMount    = "/app/assets"
)

type mountAPI struct {
	mu         sync.Mutex
	version    string
	badVersion string
	badLeft    int
	posts      []map[string]any
	patches    []map[string]any
	deletes    []string
	fileRows   []map[string]any
	persistent []map[string]any
	freezeRows bool
	listStatus int
	// listOKRemaining serves that many successful lists before listStatus.
	// Plan refresh and Delete run in separate provider processes, so a
	// Delete error is visible only after the plan refresh has succeeded.
	listOKRemaining    int
	postStatus         int
	patchStatus        int
	deleteStatus       int
	badRows            []map[string]any
	badGets            int
	servedUnsafe       bool
	deletedWhileUnsafe bool
	armed              bool
	armedDeletes       int
}

func (a *mountAPI) serveBadVersion(v string, n int) {
	a.mu.Lock()
	a.badVersion = v
	a.badLeft = n
	a.mu.Unlock()
}

func (a *mountAPI) serveBadRows(rows []map[string]any, gets int) {
	a.mu.Lock()
	a.badRows = rows
	a.badGets = gets
	a.mu.Unlock()
}

func (a *mountAPI) setListStatus(status int) {
	a.mu.Lock()
	a.listStatus = status
	a.listOKRemaining = 0
	a.mu.Unlock()
}

func (a *mountAPI) failListAfterOK(status, ok int) {
	a.mu.Lock()
	a.listStatus = status
	a.listOKRemaining = ok
	a.mu.Unlock()
}

func (a *mountAPI) setPatchStatus(status int) {
	a.mu.Lock()
	a.patchStatus = status
	a.mu.Unlock()
}

func startMountAPI(version string) (*httptest.Server, *mountAPI) {
	api := &mountAPI{version: version}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/version", api.versionHandler)
	mux.HandleFunc("POST /api/v1/applications/{uuid}/storages", api.post)
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/storages", api.patch)
	mux.HandleFunc("GET /api/v1/applications/{uuid}/storages", api.list)
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/storages/{storage}", api.del)
	return httptest.NewServer(mux), api
}

func (a *mountAPI) versionHandler(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	ver := a.version
	if a.badLeft > 0 {
		ver = a.badVersion
		a.badLeft--
		a.armed = true
	} else {
		a.armed = false
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/html")
	_, _ = io.WriteString(w, ver)
}

func (a *mountAPI) post(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(w, r)
	if body == nil {
		return
	}
	a.mu.Lock()
	status := a.postStatus
	if status == 0 {
		status = http.StatusCreated
	}
	if status != http.StatusCreated {
		a.mu.Unlock()
		http.Error(w, `{"message":"create failed"}`, status)
		return
	}
	a.posts = append(a.posts, body)
	if !a.freezeRows {
		a.fileRows = []map[string]any{postedFileRow(body)}
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"uuid": dirStorUUID})
}

func postedFileRow(body map[string]any) map[string]any {
	return map[string]any{
		"uuid":                      dirStorUUID,
		"fs_path":                   body["fs_path"],
		"mount_path":                body["mount_path"],
		"is_directory":              true,
		"is_host_file":              false,
		"is_preview_suffix_enabled": true,
	}
}

func (a *mountAPI) patch(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(w, r)
	if body == nil {
		return
	}
	a.mu.Lock()
	status := a.patchStatus
	if status == 0 {
		status = http.StatusOK
	}
	a.patches = append(a.patches, body)
	if status != http.StatusOK {
		a.mu.Unlock()
		http.Error(w, `{"message":"patch failed"}`, status)
		return
	}
	if !a.freezeRows && len(a.fileRows) > 0 {
		if mount, ok := body["mount_path"]; ok {
			a.fileRows[0]["mount_path"] = mount
		}
		if preview, ok := body["is_preview_suffix_enabled"]; ok {
			a.fileRows[0]["is_preview_suffix_enabled"] = preview
		}
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"uuid": dirStorUUID})
}

func (a *mountAPI) list(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	status := a.listStatus
	if a.listOKRemaining > 0 {
		a.listOKRemaining--
		status = 0
	}
	rows := append([]map[string]any{}, a.fileRows...)
	persistent := append([]map[string]any{}, a.persistent...)
	if a.badGets > 0 {
		rows = append([]map[string]any{}, a.badRows...)
		a.badGets--
		a.servedUnsafe = true
	} else {
		a.servedUnsafe = false
	}
	a.mu.Unlock()
	if status != 0 && status != http.StatusOK {
		msg := `{"message":"list failed"}`
		if status == http.StatusNotFound {
			msg = `{"message":"Application not found."}`
		}
		http.Error(w, msg, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"persistent_storages": persistent,
		"file_storages":       rows,
	})
}

func (a *mountAPI) del(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	status := a.deleteStatus
	if status != 0 && status != http.StatusNoContent {
		a.mu.Unlock()
		http.Error(w, `{"message":"delete failed"}`, status)
		return
	}
	a.deletes = append(a.deletes, r.PathValue("storage"))
	if a.servedUnsafe {
		a.deletedWhileUnsafe = true
	}
	if a.armed {
		a.armedDeletes++
	}
	a.fileRows = nil
	a.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func decodeBody(w http.ResponseWriter, r *http.Request) map[string]any {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"message":"bad json"}`, http.StatusBadRequest)
		return nil
	}
	return body
}

func (a *mountAPI) postCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.posts)
}

func (a *mountAPI) patchCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.patches)
}

func (a *mountAPI) deleteCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.deletes)
}

func (a *mountAPI) postBody(i int) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.posts[i]
}

func (a *mountAPI) patchBody(i int) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.patches[i]
}

func dirConfig(endpoint, fsPath, mount string, readOnly, preview *bool) string {
	extra := ""
	if readOnly != nil {
		extra += fmt.Sprintf("\n  read_only = %t", *readOnly)
	}
	if preview != nil {
		extra += fmt.Sprintf("\n  is_preview_suffix_enabled = %t", *preview)
	}
	return fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_directory_mount" "test" {
  application_uuid = %q
  fs_path          = %q
  mount_path       = %q
  %s
}
`, endpoint, dirAppUUID, fsPath, mount, extra)
}

func boolPtr(v bool) *bool { return &v }

func assertOnlyKeys(t *testing.T, body map[string]any, keys ...string) {
	t.Helper()
	allowed := map[string]bool{}
	for _, key := range keys {
		allowed[key] = true
	}
	for key := range body {
		if !allowed[key] {
			t.Errorf("unexpected key %q in %#v", key, body)
		}
	}
	for _, key := range keys {
		if _, ok := body[key]; !ok {
			t.Errorf("missing key %q in %#v", key, body)
		}
	}
}

func TestDirectoryMountResource_Create(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"4.4.0", "4.7.13.20261229.1"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI(version)
			defer srv.Close()
			cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: cfg,
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr("coolify_directory_mount.test", "uuid", dirStorUUID),
						resource.TestCheckResourceAttr("coolify_directory_mount.test", "fs_path", dirFsPath),
						resource.TestCheckResourceAttr("coolify_directory_mount.test", "mount_path", dirMount),
						resource.TestCheckResourceAttr("coolify_directory_mount.test", "read_only", "false"),
						resource.TestCheckResourceAttr("coolify_directory_mount.test", "is_preview_suffix_enabled", "true"),
					),
				}},
			})
			if api.postCount() != 1 {
				t.Fatalf("posts = %d", api.postCount())
			}
			if api.patchCount() != 0 {
				t.Fatalf("patches = %d, want 0 when preview stays true", api.patchCount())
			}
			body := api.postBody(0)
			assertOnlyKeys(t, body, "type", "is_directory", "fs_path", "mount_path")
			if body["type"] != "file" || body["is_directory"] != true || body["fs_path"] != dirFsPath || body["mount_path"] != dirMount {
				t.Fatalf("POST body = %#v", body)
			}
			if api.deleteCount() != 1 {
				t.Fatalf("deletes = %d", api.deleteCount())
			}
		})
	}
}

func TestDirectoryMountResource_ReadOnlyRoundTrip(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, boolPtr(true), nil)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: cfg,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_directory_mount.test", "mount_path", dirMount),
				resource.TestCheckResourceAttr("coolify_directory_mount.test", "read_only", "true"),
			),
		}},
	})
	body := api.postBody(0)
	if body["mount_path"] != dirMount+":ro" {
		t.Fatalf("POST mount_path = %#v", body["mount_path"])
	}
	if _, ok := body["read_only"]; ok {
		t.Fatalf("POST sent read_only: %#v", body)
	}
}

func TestDirectoryMountResource_PreviewSuffixFalse(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, boolPtr(false))
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: cfg,
			Check: resource.TestCheckResourceAttr(
				"coolify_directory_mount.test", "is_preview_suffix_enabled", "false",
			),
		}},
	})
	post := api.postBody(0)
	if _, ok := post["is_preview_suffix_enabled"]; ok {
		t.Fatalf("POST sent is_preview_suffix_enabled: %#v", post)
	}
	if api.patchCount() != 1 {
		t.Fatalf("patches = %d", api.patchCount())
	}
	patch := api.patchBody(0)
	assertOnlyKeys(t, patch, "uuid", "type", "is_preview_suffix_enabled")
	if patch["type"] != "file" || patch["is_preview_suffix_enabled"] != false {
		t.Fatalf("PATCH = %#v", patch)
	}
	if _, ok := patch["name"]; ok {
		t.Fatalf("PATCH sent name: %#v", patch)
	}
}

func TestDirectoryMountResource_UpdateClearsReadOnly(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: dirConfig(srv.URL, dirFsPath, dirMount, boolPtr(true), nil)},
			{
				Config: dirConfig(srv.URL, dirFsPath, "/app/media", boolPtr(false), nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "mount_path", "/app/media"),
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "read_only", "false"),
				),
			},
		},
	})
	if api.patchCount() < 1 {
		t.Fatal("expected an update PATCH")
	}
	patch := api.patchBody(api.patchCount() - 1)
	if patch["mount_path"] != "/app/media" {
		t.Fatalf("PATCH mount_path = %#v", patch["mount_path"])
	}
	if _, ok := patch["name"]; ok {
		t.Fatalf("PATCH sent name: %#v", patch)
	}
}

func TestDirectoryMountResource_RejectsUnsafePaths(t *testing.T) {
	t.Parallel()
	app := dirAppUUID
	paths := []string{
		"/data/coolify/applications/" + app,
		"/data/coolify/applications/" + app + "/secrets",
		"assets",
		"./assets",
		"~/assets",
		"",
		"/srv/acme:ro",
		"/data/coolify//applications/" + app,
		"/data/./coolify/applications/" + app,
		"/srv/../data/coolify/applications/" + app + "/secrets",
		"/srv/./acme",
		"/srv/../etc",
		" /srv/acme/assets",
		"/srv/acme/assets ",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI("4.4.0")
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      dirConfig(srv.URL, path, dirMount, nil, nil),
					ExpectError: regexp.MustCompile(`Invalid directory mount path`),
				}},
			})
			if api.postCount() != 0 || api.deleteCount() != 0 {
				t.Fatalf("posts=%d deletes=%d", api.postCount(), api.deleteCount())
			}
		})
	}
}

func TestDirectoryMountResource_RejectsPaddingCoolifyWouldRewrite(t *testing.T) {
	t.Parallel()
	// HCL literals, not Go %q. \f is not an HCL escape. \u000c is a form feed
	// and \u00a0 is NBSP, bytes PHP trim() keeps and strings.TrimSpace drops.
	cases := []struct {
		name  string
		fs    string
		mount string
		err   string
	}{
		{name: "leading space", fs: `" /srv/acme/assets"`, mount: `"/app/assets"`, err: `Invalid directory mount path`},
		{name: "trailing space", fs: `"/srv/acme/assets "`, mount: `"/app/assets"`, err: `Invalid directory mount path`},
		{name: "leading form feed", fs: `"\u000c/srv/acme/assets"`, mount: `"/app/assets"`, err: `Invalid directory mount path`},
		{name: "leading nbsp", fs: `"\u00a0/srv/acme/assets"`, mount: `"/app/assets"`, err: `Invalid directory mount path`},
		{name: "mount trailing space", fs: `"/srv/acme/assets"`, mount: `"/app/assets "`, err: `Invalid container mount path`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI("4.4.0")
			defer srv.Close()
			cfg := fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_directory_mount" "test" {
  application_uuid = %q
  fs_path          = %s
  mount_path       = %s
}
`, srv.URL, dirAppUUID, tc.fs, tc.mount)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      cfg,
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
			if api.postCount() != 0 || api.deleteCount() != 0 {
				t.Fatalf("posts=%d deletes=%d", api.postCount(), api.deleteCount())
			}
		})
	}
}

func TestDirectoryMountResource_RejectsMountColon(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      dirConfig(srv.URL, dirFsPath, "/app/assets:ro", nil, nil),
			ExpectError: regexp.MustCompile(`Invalid container mount path`),
		}},
	})
	if api.postCount() != 0 {
		t.Fatalf("posts = %d", api.postCount())
	}
}

func TestDirectoryMountResource_VersionRefused(t *testing.T) {
	t.Parallel()
	versions := []string{"", "4.3.0", "4.1.2", "v4.2.0-test", "4.4.0-rc.1", "v4.4-rc.1", "latest", "4.7.13.20261229.0"}
	for _, version := range versions {
		name := version
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI(version)
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      dirConfig(srv.URL, dirFsPath, dirMount, nil, nil),
					ExpectError: regexp.MustCompile(`Coolify version cannot manage directory mounts`),
				}},
			})
			if api.postCount() != 0 || api.deleteCount() != 0 {
				t.Fatalf("version %q posts=%d deletes=%d", version, api.postCount(), api.deleteCount())
			}
		})
	}
}

func TestDirectoryMountResource_DeleteRefusedOnOldVersion(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"", "4.3.0", "4.4.0-rc.1", "latest"} {
		name := version
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI("4.4.0")
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)},
					{
						PreConfig:   func() { api.serveBadVersion(version, 1) },
						Config:      acctest.ProviderBlockForURL(srv.URL),
						ExpectError: regexp.MustCompile(`Coolify version cannot manage directory mounts`),
					},
				},
			})
			if api.postCount() != 1 {
				t.Fatalf("posts = %d", api.postCount())
			}
			api.mu.Lock()
			armedDeletes := api.armedDeletes
			api.mu.Unlock()
			if armedDeletes != 0 {
				t.Fatalf("DELETE ran while the version was refused: %d", armedDeletes)
			}
		})
	}
}

func TestDirectoryMountResource_DeleteMissingRow(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig: func() {
					api.mu.Lock()
					api.fileRows = nil
					api.freezeRows = true
					api.mu.Unlock()
				},
				Config:             cfg,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionCreate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionCreate),
					},
				},
			},
			{Config: acctest.ProviderBlockForURL(srv.URL)},
		},
	})
	if api.postCount() != 2 {
		t.Fatalf("posts = %d, want a second create after refresh dropped the missing row", api.postCount())
	}
	if api.deleteCount() != 0 {
		t.Fatalf("deletes = %#v, want none", api.deletes)
	}
}

func TestDirectoryMountResource_ReadParentNotFoundRecreates(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig:          func() { api.setListStatus(http.StatusNotFound) },
				Config:             cfg,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionCreate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
	if api.postCount() != 2 {
		t.Fatalf("posts = %d, want a second create after the parent 404", api.postCount())
	}
	if api.deleteCount() != 0 {
		t.Fatalf("deletes = %#v, want none", api.deletes)
	}
}

func TestDirectoryMountResource_ReadList500(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)
	var deletesAtError int
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig:   func() { api.setListStatus(http.StatusInternalServerError) },
				Config:      cfg,
				ExpectError: regexp.MustCompile(`Error reading directory mount`),
			},
			{
				PreConfig: func() {
					deletesAtError = api.deleteCount()
					api.setListStatus(0)
				},
				Config: cfg,
			},
		},
	})
	if deletesAtError != 0 {
		t.Fatalf("deletes during list 500 read = %d", deletesAtError)
	}
}

func TestDirectoryMountResource_DeleteList500(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	var deletesAtError int
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)},
			{
				PreConfig:   func() { api.failListAfterOK(http.StatusInternalServerError, 1) },
				Config:      acctest.ProviderBlockForURL(srv.URL),
				ExpectError: regexp.MustCompile(`Error deleting directory mount`),
			},
			{
				PreConfig: func() {
					deletesAtError = api.deleteCount()
					api.setListStatus(0)
				},
				Config: acctest.ProviderBlockForURL(srv.URL),
			},
		},
	})
	if deletesAtError != 0 {
		t.Fatalf("deletes during list 500 destroy = %d", deletesAtError)
	}
}

func TestDirectoryMountResource_DeleteParentNotFound(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)},
			{
				PreConfig: func() { api.failListAfterOK(http.StatusNotFound, 1) },
				Config:    acctest.ProviderBlockForURL(srv.URL),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionDestroy),
					},
				},
			},
		},
	})
	if api.deleteCount() != 0 {
		t.Fatalf("deletes = %#v, want none when the parent list is 404", api.deletes)
	}
}

func TestDirectoryMountResource_PreviewSuffixPatchError(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	api.setPatchStatus(http.StatusInternalServerError)
	cfg := dirConfig(srv.URL, dirFsPath, dirMount, nil, boolPtr(false))
	var failedPatches int
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:             cfg,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(
					"coolify_directory_mount.test", "is_preview_suffix_enabled", "false",
				),
			},
			{
				PreConfig: func() {
					failedPatches = api.patchCount()
					api.mu.Lock()
					var preview any
					if len(api.fileRows) > 0 {
						preview = api.fileRows[0]["is_preview_suffix_enabled"]
					}
					api.mu.Unlock()
					if preview != true {
						t.Fatalf("API is_preview_suffix_enabled = %#v, want true after the failed update", preview)
					}
					api.setPatchStatus(0)
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_directory_mount.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(
					"coolify_directory_mount.test", "is_preview_suffix_enabled", "false",
				),
			},
		},
	})
	if failedPatches < 1 {
		t.Fatal("create did not PATCH is_preview_suffix_enabled")
	}
	if api.patchCount() != failedPatches+1 {
		t.Fatalf("patches = %d, want one retry after %d failed preview updates", api.patchCount(), failedPatches)
	}
	last := api.patchBody(api.patchCount() - 1)
	if last["is_preview_suffix_enabled"] != false {
		t.Fatalf("retry PATCH = %#v", last)
	}
}

func TestDirectoryMountResource_DeleteRefusesLivePath(t *testing.T) {
	t.Parallel()
	app := dirAppUUID
	rows := []map[string]any{
		{"name": "double slash", "gets": 2, "row": fileRow("/data/coolify//applications/"+app, "/app/assets", true, false)},
		{"name": "dot segment", "gets": 2, "row": fileRow("/data/./coolify/applications/"+app, "/app/assets", true, false)},
		{"name": "dotdot secrets", "gets": 2, "row": fileRow("/srv/../data/coolify/applications/"+app+"/secrets", "/app/assets", true, false)},
		{"name": "relative", "gets": 2, "row": fileRow("assets", "/app/assets", true, false)},
		{"name": "under workdir", "gets": 2, "row": fileRow("/data/coolify/applications/"+app+"/secrets", "/app/assets", true, false)},
		{"name": "not directory", "gets": 1, "row": fileRow(dirFsPath, "/app/assets", false, false)},
		{"name": "host file", "gets": 1, "row": fileRow(dirFsPath, "/app/assets", true, true)},
		{"name": "leading space", "gets": 2, "row": fileRow(" /srv/acme/assets", "/app/assets", true, false)},
		{"name": "leading form feed", "gets": 2, "row": fileRow("\f/srv/acme/assets", "/app/assets", true, false)},
		{"name": "leading nbsp", "gets": 2, "row": fileRow("\u00a0/srv/acme/assets", "/app/assets", true, false)},
	}
	for _, tc := range rows {
		t.Run(tc["name"].(string), func(t *testing.T) {
			t.Parallel()
			srv, api := startMountAPI("4.4.0")
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: dirConfig(srv.URL, dirFsPath, dirMount, nil, nil)},
					{
						PreConfig: func() {
							api.serveBadRows([]map[string]any{tc["row"].(map[string]any)}, tc["gets"].(int))
						},
						Config:      acctest.ProviderBlockForURL(srv.URL),
						ExpectError: regexp.MustCompile(`directory mount`),
					},
				},
			})
			api.mu.Lock()
			unsafe := api.deletedWhileUnsafe
			api.mu.Unlock()
			if unsafe {
				t.Fatal("DELETE ran while the live row was not a safe directory mount")
			}
		})
	}
}

func fileRow(fsPath, mount string, isDirectory, isHost bool) map[string]any {
	return map[string]any{
		"uuid":                      dirStorUUID,
		"fs_path":                   fsPath,
		"mount_path":                mount,
		"is_directory":              isDirectory,
		"is_host_file":              isHost,
		"is_preview_suffix_enabled": true,
	}
}

func TestDirectoryMountResource_Import(t *testing.T) {
	t.Parallel()
	srv, api := startMountAPI("4.4.0")
	defer srv.Close()
	api.freezeRows = true
	api.fileRows = []map[string]any{fileRow(dirFsPath, dirMount+":ro", true, false)}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:             dirConfig(srv.URL, dirFsPath, dirMount, boolPtr(true), nil),
			ResourceName:       "coolify_directory_mount.test",
			ImportState:        true,
			ImportStateId:      "application:" + dirAppUUID + ":" + dirStorUUID,
			ImportStatePersist: true,
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				if len(states) != 1 {
					return fmt.Errorf("states = %d", len(states))
				}
				got := states[0].Attributes
				if got["application_uuid"] != dirAppUUID {
					return fmt.Errorf("application_uuid = %q", got["application_uuid"])
				}
				if got["uuid"] != dirStorUUID {
					return fmt.Errorf("uuid = %q", got["uuid"])
				}
				return nil
			},
		}},
	})
	if api.postCount() != 0 {
		t.Fatalf("import posts = %d", api.postCount())
	}
}

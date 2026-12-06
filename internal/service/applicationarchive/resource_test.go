package applicationarchive_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationArchiveResource_UploadsThenCreates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "site.tar.gz")
	if err := os.WriteFile(archivePath, []byte("tar-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	// HCL reads \U in a quoted string as a Unicode escape. Quote the temp path.
	hclPath := strconv.Quote(archivePath)
	var created bool
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/archive/uploads", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
		}
		if r.FormValue("upload_id") == "" {
			t.Errorf("missing upload_id")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"upload_id":"`+r.FormValue("upload_id")+`","size":9,"sha":"abc123"}`)
	})
	mux.HandleFunc("POST /api/v1/applications/archive", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"project_uuid":"aaaa0001-0001-4000-8000-000000000001"`) || !strings.Contains(string(body), `"upload_id":`) {
			t.Errorf("body = %s", body)
		}
		created = true
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"uuid":"dddd0001-0001-4000-8000-000000000001","domains":"https://example.com","deployment_uuid":"dep-3"}`)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"message":"deleted"}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_archive" "test" {
  project_uuid     = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid      = "bbbb0001-0001-4000-8000-000000000001"
  environment_name = "production"
  name             = "docs"
  archive_path     = ` + hclPath + `
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_application_archive.test", "uuid", "dddd0001-0001-4000-8000-000000000001"),
				resource.TestCheckResourceAttr("coolify_application_archive.test", "sha", "abc123"),
				resource.TestCheckResourceAttr("coolify_application_archive.test", "fqdn", "https://example.com"),
				resource.TestCheckResourceAttrSet("coolify_application_archive.test", "archive_sha256"),
			),
		}, {
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_archive" "test" {
  project_uuid     = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid      = "bbbb0001-0001-4000-8000-000000000001"
  environment_name = "production"
  name             = "docs"
  archive_path     = ` + hclPath + `
}
`,
			PlanOnly:           true,
			ExpectNonEmptyPlan: false,
		}},
	})
	if !created {
		t.Fatal("create was not called")
	}
}

func TestApplicationArchiveDeployResource_UsesUploadID(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/archive", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"upload_id":"11111111-1111-4111-8111-111111111111"}` {
			t.Errorf("body = %s", body)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"deployment_uuid":"dep-4","sha":"def","domains":"https://example.com","link":"https://coolify.example/app"}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_archive_deploy" "test" {
  application_uuid = "dddd0001-0001-4000-8000-000000000001"
  upload_id        = "11111111-1111-4111-8111-111111111111"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_application_archive_deploy.test", "deployment_uuid", "dep-4"),
				resource.TestCheckResourceAttr("coolify_application_archive_deploy.test", "sha", "def"),
			),
		}},
	})
}

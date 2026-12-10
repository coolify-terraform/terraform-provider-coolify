package projectconfig_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestProjectConfigLinkResource_PlanAllowsUnknownGitRepository(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(http.NotFoundHandler(), "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_integration_token" "source" {
  name                 = "source"
  integration_provider = "cloudflare"
  token                = "cf-token"
}

resource "coolify_project_config_link" "test" {
  project       = "demo"
  environment   = "production"
  mode          = "git"
  repository    = "https://example.com/${coolify_integration_token.source.uuid}.git"
  branch        = "main"
  source_type   = "public"
  server_uuid   = "11111111-1111-4111-8111-111111111111"
}
`,
		}},
	})
}

func TestProjectConfigLinkResource_APIMode(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	autoApply := false
	writeLink := func(w http.ResponseWriter, status int) {
		mu.Lock()
		auto := autoApply
		mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = fmt.Fprintf(w, `{"uuid":"11111111-1111-4111-8111-111111111111","mode":"api","project":"demo","environment":"production","environment_uuid":"22222222-2222-4222-8222-222222222222","auto_apply":%t,"created_at":"t"}`, auto)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/config/links", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"project":"demo","environment":"production","mode":"api","auto_apply":false}` {
			t.Errorf("create body = %s", body)
		}
		writeLink(w, http.StatusCreated)
	})
	mux.HandleFunc("GET /api/v1/config/links/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		writeLink(w, 0)
	})
	mux.HandleFunc("PATCH /api/v1/config/links/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"auto_apply":true}` {
			t.Errorf("patch body = %s", body)
		}
		mu.Lock()
		autoApply = true
		mu.Unlock()
		writeLink(w, 0)
	})
	mux.HandleFunc("DELETE /api/v1/config/links/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"message":"Disconnected."}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_project_config_link" "test" {
  project     = "demo"
  environment = "production"
  mode        = "api"
  auto_apply  = false
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_project_config_link.test", "uuid", "11111111-1111-4111-8111-111111111111"),
				resource.TestCheckResourceAttr("coolify_project_config_link.test", "suspended", "false"),
			),
		}, {
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_project_config_link" "test" {
  project     = "demo"
  environment = "production"
  mode        = "api"
  auto_apply  = true
}
`,
			Check: resource.TestCheckResourceAttr("coolify_project_config_link.test", "auto_apply", "true"),
		}},
	})
}

func TestProjectConfigLinkResource_CreateReadBackSavesState(t *testing.T) {
	t.Parallel()
	var posts, deletes atomic.Int32
	var failRead atomic.Bool
	failRead.Store(true)
	const id = "11111111-1111-4111-8111-111111111111"
	body := `{"uuid":"` + id + `","mode":"api","project":"demo","environment":"production","auto_apply":false,"created_at":"t"}`
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/config/links", func(w http.ResponseWriter, _ *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, body)
	})
	mux.HandleFunc("GET /api/v1/config/links/{uuid}", func(w http.ResponseWriter, _ *http.Request) {
		if failRead.Load() {
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, body)
	})
	mux.HandleFunc("DELETE /api/v1/config/links/{uuid}", func(w http.ResponseWriter, _ *http.Request) {
		deletes.Add(1)
		_, _ = io.WriteString(w, `{"message":"Disconnected."}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	cfg := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_project_config_link" "test" {
  project     = "demo"
  environment = "production"
  mode        = "api"
  auto_apply  = false
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      cfg,
			ExpectError: regexp.MustCompile(`(?s)project config link created but refresh failed.*Could not read project config link.*partial Terraform state was saved`),
		}, {
			PreConfig: func() { failRead.Store(false) },
			Config:    cfg,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_project_config_link.test", "uuid", id),
				func(*terraform.State) error {
					if posts.Load() != 2 {
						return fmt.Errorf("posts = %d, want 2", posts.Load())
					}
					if deletes.Load() != 1 {
						return fmt.Errorf("deletes = %d, want 1 (state was not saved if this is 0)", deletes.Load())
					}
					return nil
				},
			),
		}},
	})
}

func TestProjectConfigPlanResource_Needs480(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/environments/{uuid}/config/plan", func(http.ResponseWriter, *http.Request) {
		t.Errorf("plan was called")
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.10"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_project_config_plan" "test" {
  environment_uuid = "22222222-2222-4222-8222-222222222222"
  file             = "{\"version\":1,\"resources\":{}}"
}
`,
			ExpectError: regexp.MustCompile(`Coolify v4\.8\.0`),
		}},
	})
}

func TestProjectConfigTemplatePlanResource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/environments/{uuid}/config/template/plan", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !regexp.MustCompile(`"repository":"https://github.com/example/app"`).Match(body) || regexp.MustCompile(`"commit"`).Match(body) {
			t.Errorf("body = %s", body)
		}
		_, _ = io.WriteString(w, `{"commit":"abc","changes":[]}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_project_config_template_plan" "test" {
  environment_uuid = "22222222-2222-4222-8222-222222222222"
  repository       = "https://github.com/example/app"
  branch           = "main"
  source_type      = "public"
  server_uuid      = "bbbb0001-0001-4000-8000-000000000001"
}
`,
			Check: resource.TestCheckResourceAttrSet("coolify_project_config_template_plan.test", "plan"),
		}},
	})
}

func TestEnvironmentConfigExportDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/environments/{uuid}/config/export", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"version":1,"resources":{}}`)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_environment_config_export" "test" {
  environment_uuid = "22222222-2222-4222-8222-222222222222"
}
`,
			Check: resource.TestCheckResourceAttr("data.coolify_environment_config_export.test", "document", `{"version":1,"resources":{}}`),
		}},
	})
}

package environment_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestEnvironmentDataSource(t *testing.T) {
	t.Parallel()
	server, _ := newMockEnvironmentServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_environment" "source" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  name         = "ds-test-env"
  description  = "data source test"
}

data "coolify_environment" "test" {
  project_uuid = coolify_environment.source.project_uuid
  name         = coolify_environment.source.name
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"data.coolify_environment.test", "id",
						"coolify_environment.source", "id",
					),
					resource.TestCheckResourceAttrPair(
						"data.coolify_environment.test", "uuid",
						"coolify_environment.source", "uuid",
					),
					resource.TestCheckResourceAttr("data.coolify_environment.test", "name", "ds-test-env"),
					resource.TestCheckResourceAttr("data.coolify_environment.test", "description", "data source test"),
				),
			},
		},
	})
}

func TestEnvironmentDataSource_NotFound(t *testing.T) {
	t.Parallel()
	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer mockSrv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(mockSrv.URL) + `
data "coolify_environment" "test" {
  project_uuid = "00000000-0000-4000-8000-000000000000"
  name         = "nonexistent"
}`,
				ExpectError: regexp.MustCompile(`(?s)Error reading environment.*"nonexistent".*00000000-0000-4000-8000-000000000000`),
			},
		},
	})
}

func TestEnvironmentDataSource_MissingUUID(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects/{projectUUID}/{envName}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"name":"production","description":"default"}`))
	})
	server := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(server.URL) + `
data "coolify_environment" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  name         = "production"
}
`,
			ExpectError: regexp.MustCompile(`without a uuid`),
		}},
	})
}

func TestEnvironmentDataSource_UnknownSkipsRead(t *testing.T) {
	t.Parallel()
	var called atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		t.Errorf("API requested while argument is unknown: %s", r.URL.RequestURI())
		http.Error(w, `{"message":"must not be read"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "terraform_data" "ref" {
  input = "11111111-1111-4111-8111-111111111111"
}

data "coolify_environment" "test" {
  project_uuid = terraform_data.ref.output
  name         = "production"
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

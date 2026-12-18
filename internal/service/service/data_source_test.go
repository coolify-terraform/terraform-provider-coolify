package service_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServiceDataSource(t *testing.T) {
	t.Parallel()
	svc := &client.Service{
		UUID:            "cccc0001-0001-4000-8000-000000000001",
		Name:            "my-plausible",
		Description:     "Analytics service",
		Type:            "plausible",
		ServerUUID:      "bbbb0001-0001-4000-8000-000000000001",
		ProjectUUID:     "aaaa0001-0001-4000-8000-000000000001",
		EnvironmentName: "production",
		Status:          "running",
	}

	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/services/") {
			uuid := strings.TrimPrefix(r.URL.Path, "/api/v1/services/")
			if uuid == svc.UUID {
				json.NewEncoder(w).Encode(svc)
				return
			}
		}
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer mockSrv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

data "coolify_service" "test" {
  uuid = %q
}
`, mockSrv.URL, svc.UUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_service.test", "uuid", "cccc0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "name", "my-plausible"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "description", "Analytics service"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "type", "plausible"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "server_uuid", "bbbb0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "project_uuid", "aaaa0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "environment_name", "production"),
					resource.TestCheckResourceAttr("data.coolify_service.test", "status", "running"),
				),
			},
		},
	})
}

func TestServiceDataSource_NotFound(t *testing.T) {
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
data "coolify_service" "test" {
  uuid = "00000000-0000-4000-8000-000000000000"
}`,
				ExpectError: regexp.MustCompile(`Error reading service`),
			},
		},
	})
}

func TestServiceDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_service" "test" {
  uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

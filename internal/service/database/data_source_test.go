package database_test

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
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDatabaseDataSource(t *testing.T) {
	t.Parallel()
	dbUUID := "cccc0006-0006-4000-8000-000000000001"
	var publicPort int64 = 5432

	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/"+dbUUID) {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":                      dbUUID,
				"name":                      "my-postgresql",
				"description":               "Production database",
				"type":                      "postgresql",
				"image":                     "postgres:16",
				"is_public":                 true,
				"public_port":               publicPort,
				"server_uuid":               "bbbb0001-0001-4000-8000-000000000001",
				"project_uuid":              "aaaa0001-0001-4000-8000-000000000001",
				"environment_name":          "production",
				"limits_memory":             "0",
				"limits_memory_swap":        "0",
				"limits_memory_swappiness":  60,
				"limits_memory_reservation": "0",
				"limits_cpus":               "0",
				"limits_cpuset":             "0",
				"limits_cpu_shares":         1024,
				"is_log_drain_enabled":      true,
				"is_include_timestamps":     true,
				"enable_ssl":                true,
				"ssl_mode":                  "require",
				"health_check_enabled":      true,
				"health_check_interval":     15,
				"health_check_timeout":      5,
				"health_check_retries":      5,
				"health_check_start_period": 5,
				"max_restart_count":         3,
				"restart_limit_reached":     true,
			})
			return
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

data "coolify_database" "test" {
  uuid = %q
}
`, mockSrv.URL, dbUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_database.test", "uuid", dbUUID),
					resource.TestCheckResourceAttr("data.coolify_database.test", "name", "my-postgresql"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "description", "Production database"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "type", "postgresql"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "image", "postgres:16"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "is_public", "true"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "public_port", "5432"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "server_uuid", "bbbb0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "project_uuid", "aaaa0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "environment_name", "production"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "is_log_drain_enabled", "true"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "is_include_timestamps", "true"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "enable_ssl", "true"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "ssl_mode", "require"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "health_check_enabled", "true"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "health_check_interval", "15"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "health_check_timeout", "5"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "health_check_retries", "5"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "health_check_start_period", "5"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "max_restart_count", "3"),
					resource.TestCheckResourceAttr("data.coolify_database.test", "restart_limit_reached", "true"),
				),
			},
		},
	})
}

func TestDatabaseDataSource_NotFound(t *testing.T) {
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
data "coolify_database" "test" {
  uuid = "00000000-0000-4000-8000-000000000000"
}`,
				ExpectError: regexp.MustCompile(`Error reading database`),
			},
		},
	})
}

func TestDatabaseDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_database" "test" {
  uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

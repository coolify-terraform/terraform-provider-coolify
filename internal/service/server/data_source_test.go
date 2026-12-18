package server_test

import (
	"encoding/json"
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

func TestServerDataSource(t *testing.T) {
	t.Parallel()
	backupPct := 40
	srv := &client.Server{
		UUID:          "cccc0002-0002-4000-8000-000000000001",
		Name:          "data-source-server",
		Description:   "A server for testing",
		IP:            "192.168.1.100",
		Port:          22,
		User:          "root",
		IsBuildServer: false,
		IsReachable:   true,
		IsUsable:      true,
		Settings: &client.ServerSettings{
			ConcurrentBuilds:                     2,
			DynamicTimeout:                       3600,
			DeploymentQueueLimit:                 0,
			ConnectionTimeout:                    0,
			ServerDiskUsageNotificationThreshold: 80,
			ComposeVersion:                       "2.29.1", DockerVersion: "27.0.3",
			BackupCompressionCPUPercentage: &backupPct,
			ServerDiskUsageCheckFrequency:  "*/5 * * * *",
		},
	}

	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/servers/") {
			uuid := strings.TrimPrefix(r.URL.Path, "/api/v1/servers/")
			if uuid == srv.UUID {
				json.NewEncoder(w).Encode(srv)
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
				Config: acctest.ProviderBlockForURL(mockSrv.URL) + `
data "coolify_server" "test" {
  uuid = "cccc0002-0002-4000-8000-000000000001"
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_server.test", "uuid", "cccc0002-0002-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "name", "data-source-server"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "description", "A server for testing"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "ip", "192.168.1.100"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "port", "22"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "user", "root"),
					resource.TestCheckNoResourceAttr("data.coolify_server.test", "private_key_uuid"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "is_build_server", "false"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "is_reachable", "true"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "is_usable", "true"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "concurrent_builds", "2"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "dynamic_timeout", "3600"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "deployment_queue_limit", "0"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "connection_timeout", "10"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "server_disk_usage_notification_threshold", "80"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "compose_version", "2.29.1"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "docker_version", "27.0.3"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "backup_compression_cpu_percentage", "40"),
					resource.TestCheckResourceAttr("data.coolify_server.test", "server_disk_usage_check_frequency", "*/5 * * * *"),
				),
			},
		},
	})
}

func TestServerDataSource_NotFound(t *testing.T) {
	t.Parallel()
	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer mockSrv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(mockSrv.URL) + `
data "coolify_server" "test" {
  uuid = "00000000-0000-4000-8000-000000000000"
}`,
				ExpectError: regexp.MustCompile(`Error reading server`),
			},
		},
	})
}

func TestServerDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_server" "test" {
  uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

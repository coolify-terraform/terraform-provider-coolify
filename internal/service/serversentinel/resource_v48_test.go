package serversentinel_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServerSentinelResource_Coolify48Fields(t *testing.T) {
	t.Parallel()
	const serverUUID = "aaaa0001-0001-4000-8000-000000000001"
	store := map[string]any{"is_sentinel_enabled": true}
	srv, _ := newSentinelServerVersion(t, "4.8.0-rc.1", store, func(_ http.ResponseWriter, body map[string]any) bool {
		if _, disableOnly := body["is_sentinel_enabled"]; disableOnly && len(body) == 1 {
			return false
		}
		if body["is_build_server_sentinel_enabled"] != true {
			t.Errorf("is_build_server_sentinel_enabled: %#v", body)
		}
		if body["is_sentinel_pull_enabled"] != true {
			t.Errorf("is_sentinel_pull_enabled: %#v", body)
		}
		if body["is_container_log_archive_enabled"] != false {
			t.Errorf("is_container_log_archive_enabled: %#v", body)
		}
		if body["log_archive_max_file_mb"] != float64(8) || body["log_archive_max_total_mb"] != float64(2048) || body["log_archive_retention_days"] != float64(14) {
			t.Errorf("log archive limits: %#v", body)
		}
		return false
	})
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server_sentinel" "test" {
  server_uuid                        = "` + serverUUID + `"
  is_build_server_sentinel_enabled   = true
  is_sentinel_pull_enabled           = true
  is_container_log_archive_enabled   = false
  log_archive_max_file_mb            = 8
  log_archive_max_total_mb           = 2048
  log_archive_retention_days         = 14
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "is_build_server_sentinel_enabled", "true"),
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "is_sentinel_pull_enabled", "true"),
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "is_container_log_archive_enabled", "false"),
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "log_archive_max_file_mb", "8"),
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "log_archive_max_total_mb", "2048"),
				resource.TestCheckResourceAttr("coolify_server_sentinel.test", "log_archive_retention_days", "14"),
			),
		}},
	})
}

func TestServerSentinelResource_Coolify48Needs480(t *testing.T) {
	t.Parallel()
	store := map[string]any{"is_sentinel_enabled": true}
	srv, _ := newSentinelServerVersion(t, "4.7.10", store, func(http.ResponseWriter, map[string]any) bool {
		t.Error("sentinel PATCH sent on Coolify 4.7.10")
		return false
	})
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_server_sentinel", "test", `
				server_uuid              = "aaaa0001-0001-4000-8000-000000000001"
				is_sentinel_pull_enabled = true
			`),
			ExpectError: regexp.MustCompile(`Coolify v4\.8\.0`),
		}},
	})
}

func TestServerSentinelResource_BuildServerSentinelNeeds480(t *testing.T) {
	t.Parallel()
	store := map[string]any{"is_sentinel_enabled": true}
	srv, _ := newSentinelServerVersion(t, "4.7.13", store, func(http.ResponseWriter, map[string]any) bool {
		t.Error("sentinel PATCH sent on Coolify 4.7.13")
		return false
	})
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_server_sentinel", "test", `
				server_uuid                        = "aaaa0001-0001-4000-8000-000000000001"
				is_build_server_sentinel_enabled   = true
			`),
			ExpectError: regexp.MustCompile(`is_build_server_sentinel_enabled`),
		}},
	})
}

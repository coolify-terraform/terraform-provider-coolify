package serverproxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServerProxyResource_UnknownHostStatus(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var patched map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/servers/{uuid}/proxy", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPatch {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
				http.Error(w, `{"message":"bad"}`, http.StatusBadRequest)
				return
			}
			mu.Lock()
			patched = body
			mu.Unlock()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"proxy_type":          "traefik",
			"redirect_enabled":    true,
			"unknown_host_status": 404,
		})
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_server_proxy", "test", `
				server_uuid          = "aaaa0001-0001-4000-8000-000000000001"
				unknown_host_status  = 404
			`),
			Check: resource.TestCheckResourceAttr("coolify_server_proxy.test", "unknown_host_status", "404"),
		}},
	})
	mu.Lock()
	defer mu.Unlock()
	if patched["unknown_host_status"] != float64(404) {
		t.Fatalf("unknown_host_status = %v", patched["unknown_host_status"])
	}
}

func TestServerProxyResource_UnknownHostStatusNeeds480(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/servers/{uuid}/proxy", func(w http.ResponseWriter, r *http.Request) {
		t.Error("proxy API called on Coolify 4.7.10")
		http.Error(w, `{"message":"no"}`, http.StatusBadRequest)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.10"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_server_proxy", "test", `
				server_uuid         = "aaaa0001-0001-4000-8000-000000000001"
				unknown_host_status = 503
			`),
			ExpectError: regexp.MustCompile(`Coolify v4\.8\.0`),
		}},
	})
}

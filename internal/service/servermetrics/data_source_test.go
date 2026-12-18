package servermetrics_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServerMetricsDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/servers/{uuid}/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("types") != "cpu,disk" {
			t.Errorf("types = %q", r.URL.Query().Get("types"))
		}
		_, _ = w.Write([]byte(`{"cpu":[[1,2]],"disk":[[3,4]]}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_server_metrics" "test" {
  server_uuid = "bbbb0001-0001-4000-8000-000000000001"
  types       = "cpu,disk"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_server_metrics.test", "cpu.0.value", "2"),
				resource.TestCheckResourceAttr("data.coolify_server_metrics.test", "disk.0.timestamp_ms", "3"),
			),
		}},
	})
}

func TestServerMetricsDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_server_metrics" "test" {
  server_uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

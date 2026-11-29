package applicationmetrics_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationMetricsDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{uuid}/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("minutes") != "30" || r.URL.Query().Has("from") {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cpu":[[1000,1.25]],"memory":null}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_application_metrics" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  minutes          = 30
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_application_metrics.test", "cpu.0.timestamp_ms", "1000"),
				resource.TestCheckResourceAttr("data.coolify_application_metrics.test", "cpu.0.value", "1.25"),
				resource.TestCheckResourceAttr("data.coolify_application_metrics.test", "memory.#", "0"),
			),
		}},
	})
}

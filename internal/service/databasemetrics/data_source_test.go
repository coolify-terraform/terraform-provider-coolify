package databasemetrics_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDatabaseMetricsDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/databases/{uuid}/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unset query was sent: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"cpu":null,"memory":[[5,9]]}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_database_metrics" "test" {
  database_uuid = "bbbb0001-0001-4000-8000-000000000001"
}
`,
			Check: resource.TestCheckResourceAttr("data.coolify_database_metrics.test", "memory.0.value", "9"),
		}},
	})
}

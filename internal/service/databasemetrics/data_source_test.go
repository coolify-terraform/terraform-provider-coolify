package databasemetrics_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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

func TestDatabaseMetricsDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_database_metrics" "test" {
  database_uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

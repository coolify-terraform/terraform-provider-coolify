package servicetraffic_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServiceTrafficDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/services/{uuid}/traffic", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"enabled":true,"range":"24h","overview":{"requests":2},"series":null,"top_paths":null,"breakdowns":null,"attribution":null}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_service_traffic" "test" {
  service_uuid = "bbbb0001-0001-4000-8000-000000000001"
}
`,
			Check: resource.TestCheckResourceAttr("data.coolify_service_traffic.test", "overview", `{"requests":2}`),
		}},
	})
}

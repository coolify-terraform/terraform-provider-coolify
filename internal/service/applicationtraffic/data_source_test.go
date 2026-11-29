package applicationtraffic_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationTrafficDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{uuid}/traffic", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("range") != "7d" {
			t.Errorf("range = %q", r.URL.Query().Get("range"))
		}
		_, _ = w.Write([]byte(`{"enabled":false,"range":"7d","overview":null,"series":[{"requests":1}],"top_paths":null,"breakdowns":null,"attribution":null}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_application_traffic" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  range            = "7d"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_application_traffic.test", "enabled", "false"),
				resource.TestCheckResourceAttr("data.coolify_application_traffic.test", "series", `[{"requests":1}]`),
			),
		}},
	})
}

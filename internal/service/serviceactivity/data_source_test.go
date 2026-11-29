package serviceactivity_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServiceActivityDataSource(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/services/{uuid}/activities/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "9" {
			t.Errorf("id = %s", r.PathValue("id"))
		}
		_, _ = w.Write([]byte(`{"id":9,"status":"finished","exit_code":0,"output":null,"created_at":"t1","updated_at":"t2","finished_at":"t2"}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_service_activity" "test" {
  service_uuid = "bbbb0001-0001-4000-8000-000000000001"
  activity_id  = 9
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_service_activity.test", "status", "finished"),
				resource.TestCheckResourceAttr("data.coolify_service_activity.test", "exit_code", "0"),
			),
		}},
	})
}

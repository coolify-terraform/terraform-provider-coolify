package applicationdestinationdeploy_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationDestinationDeployResource_OmitsForce(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/destinations/{destination_uuid}/deploy", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{}` {
			t.Errorf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"message":"Deployment request queued.","deployment_uuid":"dep-2"}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_destination_deploy" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  destination_uuid = "cccc0001-0001-4000-8000-000000000001"
}
`,
			Check: resource.TestCheckResourceAttr("coolify_application_destination_deploy.test", "deployment_uuid", "dep-2"),
		}},
	})
}

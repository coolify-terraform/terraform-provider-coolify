package serverexec_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServerExecResource_OmitsTimeout(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers/{uuid}/exec", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"command":"true"}` {
			t.Errorf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"exit_code":0,"stdout":"","stderr":""}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server_exec" "test" {
  server_uuid = "bbbb0001-0001-4000-8000-000000000001"
  command     = "true"
}
`,
			Check: resource.TestCheckResourceAttr("coolify_server_exec.test", "exit_code", "0"),
		}},
	})
}

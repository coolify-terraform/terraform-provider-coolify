package applicationexec_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationExecResource_SendsCommand(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/exec", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != "bbbb0001-0001-4000-8000-000000000001" {
			t.Errorf("uuid = %s", r.PathValue("uuid"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"command":"true","timeout":2}` {
			t.Errorf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"exit_code":0,"stdout":"ok","stderr":""}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_exec" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  command          = "true"
  timeout          = 2
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_application_exec.test", "exit_code", "0"),
				resource.TestCheckResourceAttr("coolify_application_exec.test", "stdout", "ok"),
			),
		}},
	})
}

func TestApplicationExecResource_Needs480(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/exec", func(http.ResponseWriter, *http.Request) {
		t.Errorf("exec was called on Coolify 4.7")
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.10"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_exec" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  command          = "true"
}
`,
			ExpectError: regexp.MustCompile(`Coolify v4\.8\.0`),
		}},
	})
}

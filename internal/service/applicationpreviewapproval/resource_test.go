package applicationpreviewapproval_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestApplicationPreviewApprovalResource(t *testing.T) {
	t.Parallel()
	const commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/previews/{pull_request_id}/approve", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("pull_request_id") != "12" {
			t.Errorf("pull_request_id = %s", r.PathValue("pull_request_id"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"commit":"`+commit+`"}` {
			t.Errorf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"message":"Commit approved. Preview deployment queued.","deployment_uuid":"dep-1"}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_application_preview_approval" "test" {
  application_uuid = "bbbb0001-0001-4000-8000-000000000001"
  pull_request_id  = 12
  commit           = "` + commit + `"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_application_preview_approval.test", "deployment_uuid", "dep-1"),
				resource.TestCheckResourceAttr("coolify_application_preview_approval.test", "message", "Commit approved. Preview deployment queued."),
			),
		}},
	})
}

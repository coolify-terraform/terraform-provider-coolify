package notificationntfy_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestNtfyNotificationDataSource_Read(t *testing.T) {
	t.Parallel()
	store := &mockNtfy{
		EventStore: notificationcommon.EventStore{ServerDiskUsage: true},
		URL:        "https://ntfy.example", Topic: "ops", AuthMethod: "none",
		PrioritySuccess: 2, PriorityInfo: 3, PriorityWarning: 4, PriorityError: 5,
	}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_notification_ntfy" "test" {}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_notification_ntfy.test", "id", "current"),
				resource.TestCheckResourceAttr("data.coolify_notification_ntfy.test", "server_disk_usage", "true"),
				resource.TestCheckResourceAttr("data.coolify_notification_ntfy.test", "topic", "ops"),
				resource.TestCheckResourceAttr("data.coolify_notification_ntfy.test", "priority_info", "3"),
			),
		}},
	})
}

func TestNtfyNotificationDataSource_OldCoolify(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.10"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_notification_ntfy" "test" {}
`,
			ExpectError: regexp.MustCompile(`require Coolify >= 4.8.0`),
		}},
	})
}

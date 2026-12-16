package notificationgotify_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestGotifyNotificationDataSource_Read(t *testing.T) {
	t.Parallel()
	store := &mockGotify{
		EventStore: notificationcommon.EventStore{ServerDiskUsage: true},
		URL:        "https://gotify.example",
		Enabled:    true,
	}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_notification_gotify" "test" {}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_notification_gotify.test", "id", "current"),
				resource.TestCheckResourceAttr("data.coolify_notification_gotify.test", "server_disk_usage", "true"),
				resource.TestCheckResourceAttr("data.coolify_notification_gotify.test", "url", "https://gotify.example"),
				resource.TestCheckResourceAttr("data.coolify_notification_gotify.test", "enabled", "true"),
			),
		}},
	})
}

func TestGotifyNotificationDataSource_OldCoolify(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.11"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_notification_gotify" "test" {}
`,
			ExpectError: regexp.MustCompile(`preview / next`),
		}},
	})
}

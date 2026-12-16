package notificationgotify_test

import (
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccGotifyNotificationResource(t *testing.T) {
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfNoNotificationAPI(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	acctest.AccTestSkipIfNoGotifyAPI(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ConfigProviderBlock() + `
resource "coolify_notification_gotify" "test" {
  enabled            = false
  url                = "https://example.com"
  deployment_failure = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "id", "current"),
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "enabled", "false"),
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "deployment_failure", "true"),
				),
			},
			{
				ResourceName:            "coolify_notification_gotify.test",
				ImportState:             true,
				ImportStateId:           "current",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"url", "token"},
			},
		},
	})
}

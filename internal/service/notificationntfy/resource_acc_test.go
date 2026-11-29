package notificationntfy_test

import (
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccNtfyNotificationResource(t *testing.T) {
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfNoNotificationAPI(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ConfigProviderBlock() + `
resource "coolify_notification_ntfy" "test" {
  enabled            = false
  url                = "https://example.com"
  topic              = "coolify-tf-acc"
  auth_method        = "none"
  deployment_failure = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "id", "current"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "enabled", "false"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "deployment_failure", "true"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "auth_method", "none"),
				),
			},
			{
				Config: acctest.ConfigProviderBlock() + `
resource "coolify_notification_ntfy" "test" {
  enabled              = false
  url                  = "https://example.com"
  topic                = "coolify-tf-acc"
  auth_method          = "none"
  deployment_failure   = true
  server_auto_update   = true
}
`,
				Check: resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "server_auto_update", "true"),
			},
			{
				ResourceName:            "coolify_notification_ntfy.test",
				ImportState:             true,
				ImportStateId:           "current",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"url", "topic", "token", "username", "password"},
			},
		},
	})
}

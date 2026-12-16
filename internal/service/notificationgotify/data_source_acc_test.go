package notificationgotify_test

import (
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccGotifyNotificationDataSource(t *testing.T) {
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfNoNotificationAPI(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	acctest.AccTestSkipIfNoGotifyAPI(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + `
data "coolify_notification_gotify" "test" {}
`,
			Check: resource.TestCheckResourceAttr("data.coolify_notification_gotify.test", "id", "current"),
		}},
	})
}

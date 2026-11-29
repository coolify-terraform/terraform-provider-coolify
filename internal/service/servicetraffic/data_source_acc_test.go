package servicetraffic_test

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccServiceTrafficDataSource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-svc-traffic")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" {
  name = %q
}
resource "coolify_service" "test" {
  project_uuid = coolify_project.test.uuid
  server_uuid  = %q
  type         = "uptime-kuma"
}
data "coolify_service_traffic" "test" {
  service_uuid = coolify_service.test.uuid
}
`, name, serverUUID),
			Check: resource.TestCheckResourceAttrSet("data.coolify_service_traffic.test", "enabled"),
		}},
	})
}

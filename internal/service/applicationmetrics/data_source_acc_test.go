package applicationmetrics_test

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApplicationMetricsDataSource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-app-metrics")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" {
  name = %q
}
resource "coolify_application_docker_image" "test" {
  project_uuid  = coolify_project.test.uuid
  server_uuid   = %q
  name          = %q
  docker_image  = "nginx:alpine"
  ports_exposes = "80"
}
data "coolify_application_metrics" "test" {
  application_uuid = coolify_application_docker_image.test.uuid
}
`, name, serverUUID, name),
			Check: resource.TestCheckResourceAttrSet("data.coolify_application_metrics.test", "application_uuid"),
		}},
	})
}

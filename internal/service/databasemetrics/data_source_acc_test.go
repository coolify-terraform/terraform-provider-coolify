package databasemetrics_test

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatabaseMetricsDataSource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-db-metrics")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" {
  name = %q
}
resource "coolify_database_postgresql" "test" {
  project_uuid = coolify_project.test.uuid
  server_uuid  = %q
  name         = %q
}
data "coolify_database_metrics" "test" {
  database_uuid = coolify_database_postgresql.test.uuid
}
`, name, serverUUID, name),
			Check: resource.TestCheckResourceAttrSet("data.coolify_database_metrics.test", "database_uuid"),
		}},
	})
}

package influxdb_test

import (
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccInfluxdbDatabaseDataSources(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	acctest.TestAccPreCheck(t)
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-influx-ds")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             acctest.AccCheckDestroy("coolify_database_influxdb", "/api/v1/databases/"),
		Steps: []resource.TestStep{
			{
				Config: acctest.AccTestDatabaseConfig("coolify_database_influxdb", name, serverUUID, "") + `
data "coolify_database" "test" {
  uuid = coolify_database_influxdb.test.uuid
}

data "coolify_databases" "all" {
  depends_on = [coolify_database_influxdb.test]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.coolify_database.test", "uuid", "coolify_database_influxdb.test", "uuid"),
					resource.TestCheckResourceAttrPair("data.coolify_database.test", "name", "coolify_database_influxdb.test", "name"),
					resource.TestCheckResourceAttrSet("data.coolify_databases.all", "databases.#"),
				),
			},
		},
	})
}

func TestAccInfluxdbDatabaseResource_CRUD(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	acctest.TestAccPreCheck(t)
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-influxdb")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             acctest.AccCheckDestroy("coolify_database_influxdb", "/api/v1/databases/"),
		Steps: []resource.TestStep{
			{
				Config: acctest.AccTestDatabaseConfig("coolify_database_influxdb", name, serverUUID, `limits_memory = "256M"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_database_influxdb.test", "uuid"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "name", name),
					resource.TestCheckResourceAttrSet("coolify_database_influxdb.test", "image"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "limits_memory", "256M"),
				),
			},
			// Idempotency check
			{
				Config:             acctest.AccTestDatabaseConfig("coolify_database_influxdb", name, serverUUID, `limits_memory = "256M"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: acctest.AccTestDatabaseConfig("coolify_database_influxdb", name, serverUUID, `
  description   = "Updated via acc test"
  limits_memory = "512M"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "description", "Updated via acc test"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "limits_memory", "512M"),
				),
			},
			{
				ResourceName:                         "coolify_database_influxdb.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateIdFunc:                    acctest.ImportStateIDFunc("coolify_database_influxdb.test", "uuid"),
				ImportStateVerifyIgnore:              []string{"influxdb_admin_password", "influxdb_admin_token", "project_uuid", "server_uuid", "environment_name"},
			},
		},
	})
}

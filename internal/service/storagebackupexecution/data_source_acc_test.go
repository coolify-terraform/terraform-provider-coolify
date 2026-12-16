package storagebackupexecution_test

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccStorageBackupExecutionsDataSource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfNoVolumeBackupExecutionsList(t)
	acctest.AccTestSkipIfNoVolumeBackupAPI(t)

	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-volrun")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testAccExecutionsConfig(name, serverUUID),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("data.coolify_storage_backup_executions.test", "pagination.total"),
				resource.TestCheckResourceAttrSet("data.coolify_storage_backup_executions.test", "uuid"),
				resource.TestCheckResourceAttrSet("data.coolify_storage_backup_executions.test", "message_included"),
				resource.TestCheckResourceAttrSet("data.coolify_storage_backup_executions.test", "executions.#"),
			),
		}},
	})
}

func testAccExecutionsConfig(name, serverUUID string) string {
	return acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" {
  name = %[1]q
}

resource "coolify_application_dockerfile" "test" {
  project_uuid        = coolify_project.test.uuid
  server_uuid         = %[2]q
  dockerfile_location = base64encode(<<-DOCKERFILE
    FROM nginx:alpine
    EXPOSE 80
  DOCKERFILE
  )
  ports_exposes = "80"
}

resource "coolify_storage" "test" {
  application_uuid = coolify_application_dockerfile.test.uuid
  name             = %[1]q
  mount_path       = "/data"
}

resource "coolify_storage_backup" "test" {
  application_uuid = coolify_application_dockerfile.test.uuid
  storage_uuid     = coolify_storage.test.uuid
  frequency        = "0 2 * * *"
  enabled          = true
  timeout          = 120
}

data "coolify_storage_backup_executions" "test" {
  application_uuid = coolify_storage_backup.test.application_uuid
  storage_uuid     = coolify_storage_backup.test.storage_uuid
}
`, name, serverUUID)
}

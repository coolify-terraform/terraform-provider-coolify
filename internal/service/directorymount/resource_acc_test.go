package directorymount_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDirectoryMount_CRUD(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.TestAccPreCheck(t)
	client := acctest.AccTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ver, err := client.GetVersion(ctx)
	if err != nil {
		t.Fatalf("get Coolify version: %v", err)
	}
	client.CoolifyVersion = ver
	if !client.SupportsApplicationDirectoryMount() {
		t.Skipf("Coolify %s does not allow application directory mounts", ver)
	}
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-dirmount")
	fsPath := "/srv/" + name

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             acctest.AccCheckNestedDestroy("coolify_directory_mount", "application_uuid", "/api/v1/applications/%s/storages"),
		Steps: []resource.TestStep{
			{
				Config: testAccDirectoryMountConfig(name, serverUUID, fsPath, "/app/assets", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_directory_mount.test", "uuid"),
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "fs_path", fsPath),
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "mount_path", "/app/assets"),
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "read_only", "false"),
				),
			},
			{
				Config:             testAccDirectoryMountConfig(name, serverUUID, fsPath, "/app/assets", false),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: testAccDirectoryMountConfig(name, serverUUID, fsPath, "/app/media", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "mount_path", "/app/media"),
					resource.TestCheckResourceAttr("coolify_directory_mount.test", "read_only", "true"),
				),
			},
			{
				ResourceName:                         "coolify_directory_mount.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateIdFunc:                    testAccDirectoryMountImportID(),
			},
		},
	})
}

func testAccDirectoryMountConfig(name, serverUUID, fsPath, mount string, readOnly bool) string {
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

resource "coolify_directory_mount" "test" {
  application_uuid = coolify_application_dockerfile.test.uuid
  fs_path          = %[3]q
  mount_path       = %[4]q
  read_only        = %[5]t
}
`, name, serverUUID, fsPath, mount, readOnly)
}

func testAccDirectoryMountImportID() resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		appRS, ok := s.RootModule().Resources["coolify_application_dockerfile.test"]
		if !ok {
			return "", fmt.Errorf("application not in state")
		}
		mountRS, ok := s.RootModule().Resources["coolify_directory_mount.test"]
		if !ok {
			return "", fmt.Errorf("directory mount not in state")
		}
		return fmt.Sprintf("application:%s:%s", appRS.Primary.Attributes["uuid"], mountRS.Primary.Attributes["uuid"]), nil
	}
}

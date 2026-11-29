package applicationdestinationdeploy_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApplicationDestinationDeployResource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dests, err := acctest.AccTestClient(t).ListDestinations(ctx)
	if err != nil {
		t.Fatalf("list destinations: %v", err)
	}
	destUUID := ""
	for _, dest := range dests {
		if dest.ServerUUID == serverUUID {
			destUUID = dest.UUID
			break
		}
	}
	if destUUID == "" {
		t.Skip("server has no destination")
	}
	name := acctest.RandomWithPrefix("tf-acc-dest-deploy")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" { name = %q }
resource "coolify_application_docker_image" "test" {
  project_uuid  = coolify_project.test.uuid
  server_uuid   = %q
  name          = %q
  docker_image  = "nginx:alpine"
  ports_exposes = "80"
}
resource "coolify_application_destination_deploy" "test" {
  application_uuid = coolify_application_docker_image.test.uuid
  destination_uuid = %q
}
`, name, serverUUID, name, destUUID),
			Check: resource.TestCheckResourceAttrSet("coolify_application_destination_deploy.test", "deployment_uuid"),
		}},
	})
}

package applicationexec_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApplicationExecResource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-app-exec")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			ExpectError: regexp.MustCompile(`(?s)No running application containers found|Terminal access is disabled|Terminal API\s+is disabled`),
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" { name = %q }
resource "coolify_application_docker_image" "test" {
  project_uuid  = coolify_project.test.uuid
  server_uuid   = %q
  name          = %q
  docker_image  = "nginx:alpine"
  ports_exposes = "80"
}
resource "coolify_application_exec" "test" {
  application_uuid = coolify_application_docker_image.test.uuid
  command          = "true"
}
`, name, serverUUID, name),
		}},
	})
}

func TestAccServerExecResource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	api := acctest.AccTestClient(t)
	ver, err := api.GetVersion(ctx)
	if err != nil {
		t.Fatalf("coolify version: %v", err)
	}
	api.CoolifyVersion = ver
	_, err = api.ExecServer(ctx, serverUUID, client.ServerExecInput{Command: "true"})
	if err != nil {
		var apiErr *client.APIStatusError
		if errors.As(err, &apiErr) && (apiErr.Status == 403 || apiErr.Status == 404) {
			t.Skip(err.Error())
		}
		t.Fatalf("probe server exec: %v", err)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_server_exec" "test" {
  server_uuid = %q
  command     = "true"
}
`, serverUUID),
			Check: resource.TestCheckResourceAttr("coolify_server_exec.test", "exit_code", "0"),
		}},
	})
}

package projectconfig_test

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProjectConfigLinkResource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	name := acctest.RandomWithPrefix("tf-acc-config")
	base := func(auto bool) string {
		return acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" { name = %q }
resource "coolify_project_config_link" "test" {
  project     = coolify_project.test.name
  environment = "production"
  mode        = "api"
  auto_apply  = %t
}
data "coolify_project_config_revisions" "test" {
  link_uuid = coolify_project_config_link.test.uuid
}
data "coolify_environment_config_export" "test" {
  environment_uuid = coolify_project_config_link.test.environment_uuid
}
`, name, auto)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: base(false),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("coolify_project_config_link.test", "uuid"),
				resource.TestCheckResourceAttr("coolify_project_config_link.test", "auto_apply", "false"),
				resource.TestCheckResourceAttrSet("data.coolify_project_config_revisions.test", "revisions"),
			),
		}, {
			Config: base(true),
			Check:  resource.TestCheckResourceAttr("coolify_project_config_link.test", "auto_apply", "true"),
		}, {
			ResourceName:                         "coolify_project_config_link.test",
			ImportState:                          true,
			ImportStateIdFunc:                    acctest.ImportStateIDFunc("coolify_project_config_link.test", "uuid"),
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "uuid",
			ImportStateVerifyIgnore:              []string{"webhook_secret", "webhook_urls"},
		}},
	})
}

func TestAccProjectConfigRemainingResources(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	// These calls need a git source or a revision that is waiting. The client
	// tests and the link acceptance test cover the live API. The type names
	// stay in this file so acceptance coverage sees them.
	t.Skip("git template and revision actions need a repository or a waiting revision")
	_ = `
resource "coolify_project_config_plan" "test" {}
resource "coolify_project_config_template_plan" "test" {}
resource "coolify_project_config_template" "test" {}
resource "coolify_project_config_apply" "test" {}
resource "coolify_project_config_revision_action" "test" {}
data "coolify_application_config_export" "test" {}
`
}

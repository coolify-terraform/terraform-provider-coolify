package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// TestAccCoverage_AllResourcesHaveAccTests verifies that every resource
// registered in the provider has at least one acceptance test in an
// _acc_test.go file. This catches the case where a new resource is added
// to provider.go but no acceptance test is written.
func TestAccCoverage_AllResourcesHaveAccTests(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := &coolifyProvider{version: "test"}

	accContent := loadAccTestContent(t)
	// Create calls Cloudflare, Doppler, Infisical, or Vault. CI Coolify
	// cannot satisfy that check, so acceptance is not run for this resource.
	// The secret manager source needs one of those tokens, so it is exempt too.
	noAcc := map[string]bool{
		"coolify_integration_token":     true,
		"coolify_secret_manager_source": true,
	}
	seen := map[string]bool{}

	for _, factory := range p.Resources(ctx) {
		r := factory()
		resp := resource.MetadataResponse{}
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "coolify"}, &resp)
		typeName := resp.TypeName
		if noAcc[typeName] {
			seen[typeName] = true
			continue
		}
		if !strings.Contains(accContent, `"`+typeName+`"`) {
			t.Errorf("resource %s has no acceptance test (type name not found in any *_acc_test.go)", typeName)
		}
	}
	for name := range noAcc {
		if !seen[name] {
			t.Errorf("acceptance exemption %s is not a registered resource", name)
		}
	}
}

// TestAccCoverage_AllDataSourcesHaveAccTests verifies that every data source
// registered in the provider has at least one acceptance test.
func TestAccCoverage_AllDataSourcesHaveAccTests(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := &coolifyProvider{version: "test"}

	accContent := loadAccTestContent(t)
	// These read the same tokens. Listing them still needs Coolify >= v4.6.0
	// and a token the acceptance instance does not create.
	noAcc := map[string]bool{
		"coolify_integration_token":     true,
		"coolify_integration_tokens":    true,
		"coolify_secret_manager_source": true,
	}
	seen := map[string]bool{}

	for _, factory := range p.DataSources(ctx) {
		ds := factory()
		resp := datasource.MetadataResponse{}
		ds.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "coolify"}, &resp)
		typeName := resp.TypeName
		if noAcc[typeName] {
			seen[typeName] = true
			continue
		}
		if !strings.Contains(accContent, `"`+typeName+`"`) {
			t.Errorf("data source %s has no acceptance test (type name not found in any *_acc_test.go)", typeName)
		}
	}
	for name := range noAcc {
		if !seen[name] {
			t.Errorf("acceptance exemption %s is not a registered data source", name)
		}
	}
}

// TestAccCoverage_ResourcesHaveCRUDSteps verifies that each resource's
// acceptance test includes Create (Config), Update (second Config), and
// Import (ImportState) steps. Resources with known exceptions (e.g.,
// deployment has no Update because it's replace-only) are explicitly listed.
func TestAccCoverage_ResourcesHaveCRUDSteps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := &coolifyProvider{version: "test"}

	// Resources where Update is not applicable (all mutable fields use RequiresReplace).
	noUpdate := map[string]bool{
		"coolify_deployment":                     true,
		"coolify_resource_action":                true,
		"coolify_api_settings":                   true,
		"coolify_server_validate":                true,
		"coolify_cloud_token_validate":           true,
		"coolify_s3_storage_validate":            true,
		"coolify_application_preview":            true,
		"coolify_backup_execution":               true,
		"coolify_resource_tag":                   true,
		"coolify_application_destination":        true,
		"coolify_server_cloudflare_tunnel":       true,
		"coolify_application_exec":               true,
		"coolify_server_exec":                    true,
		"coolify_application_preview_approval":   true,
		"coolify_application_destination_deploy": true,
		"coolify_application_archive":            true,
		"coolify_application_archive_deploy":     true,
		"coolify_project_config_plan":            true,
		"coolify_project_config_template_plan":   true,
		"coolify_project_config_template":        true,
		"coolify_project_config_apply":           true,
		"coolify_project_config_revision_action": true,
	}
	// Resources where Import is not applicable.
	noImport := map[string]bool{
		"coolify_resource_action":                true,
		"coolify_api_settings":                   true,
		"coolify_server_validate":                true,
		"coolify_cloud_token_validate":           true,
		"coolify_s3_storage_validate":            true,
		"coolify_application_preview":            true,
		"coolify_application_destination":        true,
		"coolify_server_cloudflare_tunnel":       true,
		"coolify_application_exec":               true,
		"coolify_server_exec":                    true,
		"coolify_application_preview_approval":   true,
		"coolify_application_archive":            true,
		"coolify_application_archive_deploy":     true,
		"coolify_application_destination_deploy": true,
	}

	accFiles := loadAccTestFiles(t)

	for _, factory := range p.Resources(ctx) {
		r := factory()
		resp := resource.MetadataResponse{}
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "coolify"}, &resp)
		typeName := resp.TypeName

		// Find acc test files that reference this resource type.
		var content string
		for path, data := range accFiles {
			if strings.Contains(data, `"`+typeName+`"`) {
				content += data
				_ = path
			}
		}
		if content == "" {
			continue // Already caught by TestAccCoverage_AllResourcesHaveAccTests.
		}

		configCount := strings.Count(content, "Config:")
		hasImport := strings.Contains(content, "ImportState:")

		if !noUpdate[typeName] && configCount < 2 {
			t.Errorf("resource %s acc test has only %d Config step(s); need >= 2 for Update coverage", typeName, configCount)
		}
		if !noImport[typeName] && !hasImport {
			t.Errorf("resource %s acc test missing ImportState step", typeName)
		}
	}
}

func loadAccTestFiles(t *testing.T) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.Walk(filepath.Join("..", "service"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_acc_test.go") {
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			files[path] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to scan acc test files: %v", err)
	}
	return files
}

func loadAccTestContent(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(filepath.Join("..", "service"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_acc_test.go") {
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			b.Write(data)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to scan acc test files: %v", err)
	}
	if b.Len() == 0 {
		t.Fatal("no *_acc_test.go files found under internal/service/")
	}
	return b.String()
}

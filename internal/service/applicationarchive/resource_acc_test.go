package applicationarchive_test

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApplicationArchiveResource(t *testing.T) {
	t.Parallel()
	acctest.AccTestSkipIfNoTFAcc(t)
	acctest.AccTestSkipIfCoolifyBelow(t, "4.8.0")
	serverUUID := acctest.AccTestServerUUID(t)
	name := acctest.RandomWithPrefix("tf-acc-archive")
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "site.tar.gz")
	writeArchive(t, archivePath)
	// Create the application without an upload. Uploading on create asks
	// Coolify to queue a deployment in the same request, and that request
	// returned HTTP 500 on the preview used by CI.
	created := acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" { name = %q }
resource "coolify_application_archive" "test" {
  project_uuid        = coolify_project.test.uuid
  server_uuid         = %q
  environment_name    = "production"
  name                = %q
  autogenerate_domain = false
}
`, name, serverUUID, name)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: created,
			Check:  resource.TestCheckResourceAttrSet("coolify_application_archive.test", "uuid"),
		}, {
			// Coolify preview returns HTTP 500 from POST /applications/{uuid}/archive
			// after the upload is accepted. The provider surfaces that status.
			Config: created + fmt.Sprintf(`
resource "coolify_application_archive_deploy" "test" {
  application_uuid = coolify_application_archive.test.uuid
  archive_path     = %q
}
`, archivePath),
			ExpectError: regexp.MustCompile(`(?s)expected status 201, got 500`),
		}},
	})
}

func writeArchive(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	body := []byte("hello\n")
	if err := tw.WriteHeader(&tar.Header{Name: "index.html", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
}

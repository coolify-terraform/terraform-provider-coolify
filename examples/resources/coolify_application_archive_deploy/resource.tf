resource "coolify_application_archive_deploy" "example" {
  application_uuid = coolify_application_archive.example.uuid
  archive_path     = "site-v2.tar.gz"
}

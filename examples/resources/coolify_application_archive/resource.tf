resource "coolify_application_archive" "example" {
  project_uuid     = coolify_project.example.uuid
  server_uuid      = coolify_server.example.uuid
  environment_name = "production"
  name             = "docs"
  archive_path     = "site.tar.gz"
}

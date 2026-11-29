resource "coolify_project_config_link" "example" {
  project     = coolify_project.example.name
  environment = "production"
  mode        = "api"
  auto_apply  = false
}

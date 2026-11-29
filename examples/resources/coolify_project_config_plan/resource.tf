resource "coolify_project_config_plan" "example" {
  environment_uuid = coolify_project_config_link.example.environment_uuid
  file             = file("coolify.json")
}

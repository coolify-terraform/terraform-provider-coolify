data "coolify_environment_config_export" "example" {
  environment_uuid = coolify_project_config_link.example.environment_uuid
}

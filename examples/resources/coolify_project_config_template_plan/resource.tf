resource "coolify_project_config_template_plan" "example" {
  environment_uuid = coolify_project_config_link.example.environment_uuid
  repository       = "https://github.com/example/platform"
  branch           = "main"
  source_type      = "public"
  server_uuid      = coolify_server.example.uuid
}

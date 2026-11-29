resource "coolify_project_config_apply" "example" {
  link_uuid = coolify_project_config_link.example.uuid
  file      = file("coolify.json")
}

resource "coolify_project_config_revision_action" "example" {
  revision_uuid = coolify_project_config_apply.example.revision_uuid
  action        = "approve"
}

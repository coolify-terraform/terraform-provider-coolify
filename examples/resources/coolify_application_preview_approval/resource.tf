resource "coolify_application_preview_approval" "example" {
  application_uuid = coolify_application.example.uuid
  pull_request_id  = 12
  commit           = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
}

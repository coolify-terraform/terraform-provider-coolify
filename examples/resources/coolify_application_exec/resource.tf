resource "coolify_application_exec" "example" {
  application_uuid = coolify_application.example.uuid
  command          = "hostname"
  timeout          = 5
}

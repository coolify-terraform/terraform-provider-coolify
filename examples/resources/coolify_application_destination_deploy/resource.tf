resource "coolify_application_destination_deploy" "example" {
  application_uuid = coolify_application.example.uuid
  destination_uuid = coolify_destination.example.uuid
}

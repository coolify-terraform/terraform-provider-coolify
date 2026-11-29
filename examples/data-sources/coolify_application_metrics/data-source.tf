data "coolify_application_metrics" "example" {
  application_uuid = coolify_application.example.uuid
  minutes          = 60
}

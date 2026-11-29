data "coolify_service_traffic" "example" {
  service_uuid = coolify_service.example.uuid
  range        = "7d"
}

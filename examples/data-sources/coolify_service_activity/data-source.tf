data "coolify_service_activity" "example" {
  service_uuid = coolify_service.example.uuid
  activity_id  = 1
}

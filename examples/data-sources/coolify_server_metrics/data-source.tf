data "coolify_server_metrics" "example" {
  server_uuid = coolify_server.example.uuid
  types       = "cpu,memory"
}

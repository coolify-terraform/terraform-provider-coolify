resource "coolify_server_exec" "example" {
  server_uuid = coolify_server.example.uuid
  command     = "uptime"
}

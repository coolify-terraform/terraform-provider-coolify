resource "coolify_database_influxdb" "example" {
  name                    = "metrics"
  project_uuid            = coolify_project.example.uuid
  server_uuid             = coolify_server.example.uuid
  influxdb_admin_user     = "influx"
  influxdb_admin_password = "change-me-in-production"
  influxdb_org            = "coolify"
  influxdb_bucket         = "coolify"
}

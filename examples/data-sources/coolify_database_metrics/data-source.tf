data "coolify_database_metrics" "example" {
  database_uuid = coolify_database_postgresql.example.uuid
}

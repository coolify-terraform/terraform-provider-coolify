# One page of storage backup runs.
# Current Coolify main reports 4.7.11 and has this route. Git tag v4.7.11 does not.
# Coolify next (preview 4.8.0-rc.1) removed it. An unmatched 404 fails the read.
data "coolify_storage_backup_executions" "app" {
  application_uuid = "550e8400-e29b-41d4-a716-446655440000"
  storage_uuid     = "550e8400-e29b-41d4-a716-446655440001"
  per_page         = 20
}

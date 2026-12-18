# One page of storage backup runs.
# The provider calls GET .../storages/{uuid}/backups/executions on every reported version.
# A Coolify build that answers with an unmatched 404 does not serve the list.
data "coolify_storage_backup_executions" "app" {
  application_uuid = "550e8400-e29b-41d4-a716-446655440000"
  storage_uuid     = "550e8400-e29b-41d4-a716-446655440001"
  per_page         = 20
}

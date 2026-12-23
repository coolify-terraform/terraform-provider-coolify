resource "coolify_server_sentinel" "example" {
  server_uuid        = coolify_server.example.uuid
  is_metrics_enabled = true

  # Other Sentinel settings are left as Coolify stored them.
  # An omitted value keeps the last applied value.
  #
  # is_build_server_sentinel_enabled = true
  # Coolify next after 2026-12-22. Tag v4.8.0-rc.2 rejects this key.
}

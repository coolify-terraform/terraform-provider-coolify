# Team Ntfy notification settings (Coolify >= v4.8.0).
# Import: terraform import coolify_notification_ntfy.main current
resource "coolify_notification_ntfy" "main" {
  enabled     = true
  url         = "https://ntfy.example"
  topic       = "deploys"
  auth_method = "token"
  token       = "replace-with-ntfy-token"

  deployment_failure = true
  backup_failure     = true
  server_disk_usage  = true
}

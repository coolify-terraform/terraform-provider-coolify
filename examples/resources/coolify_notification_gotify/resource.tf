# Team Gotify notification settings.
# The routes exist on Coolify next (preview 4.8.0-rc.1). Stable 4.7.11 returns 404.
# Import: terraform import coolify_notification_gotify.main current
resource "coolify_notification_gotify" "main" {
  enabled = true
  url     = "https://gotify.example"
  token   = "replace-with-gotify-app-token"

  deployment_failure = true
  backup_failure     = true
}

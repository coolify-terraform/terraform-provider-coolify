resource "coolify_directory_mount" "assets" {
  application_uuid = coolify_application.example.uuid

  # Must already exist on the destination server. Apply does not mkdir,
  # and it does not deploy the application.
  fs_path    = "/srv/acme/assets"
  mount_path = "/app/assets"
  read_only  = true

  # Coolify's default is true, which mount-binds /srv/acme/assets-pr-N
  # on a preview deploy. False keeps the shared directory.
  is_preview_suffix_enabled = false
}

resource "coolify_deployment" "assets" {
  application_uuid = coolify_application.example.uuid
  depends_on       = [coolify_directory_mount.assets]
}

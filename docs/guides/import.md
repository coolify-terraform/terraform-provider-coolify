---
page_title: "Importing Existing Resources"
subcategory: ""
description: |-
  Guide for importing existing Coolify resources into Terraform state.
---

# Importing Existing Resources

All stateful Coolify provider resources support `terraform import`. Action and validation resources (`coolify_api_settings`, `coolify_application_preview`, `coolify_cloud_token_validate`, `coolify_s3_storage_validate`, `coolify_server_validate`, `coolify_resource_action`) are lifecycle-only and do not support import.

## Finding Resource UUIDs

Use the provider's data sources or the Coolify API:

```bash
curl -s -H "Authorization: Bearer $COOLIFY_TOKEN" \
  "$COOLIFY_ENDPOINT/api/v1/projects" | jq '.[].uuid'
```

## Import Commands

Most resources use a single UUID:

```bash
terraform import coolify_project.main <project-uuid>
terraform import coolify_server.web <server-uuid>
terraform import coolify_application.api <app-uuid>
terraform import coolify_database_postgresql.db <db-uuid>
terraform import coolify_service.plausible <service-uuid>
terraform import coolify_private_key.deploy <key-uuid>
terraform import coolify_cloud_token.hetzner <token-uuid>
terraform import coolify_s3_storage.backups <s3-storage-uuid>
```

~> **Note:** After importing `coolify_s3_storage`, keep `key` and `secret` in
your configuration. Coolify may omit those sensitive fields on read unless the
API token can read sensitive data. When `coolify_database_backup` uses
`save_s3 = true`, set `s3_storage_uuid` to a managed or existing storage UUID
(for example `coolify_s3_storage.backups.uuid`).

### Team Singleton Resources (Notification Channels)

Notification channel resources are **team-scoped singletons**: one configuration
per Coolify team (selected by the API token). There is no UUID. Import with the
literal id `current`:

```bash
terraform import coolify_notification_discord.main current
terraform import coolify_notification_slack.main current
terraform import coolify_notification_email.main current
terraform import coolify_notification_telegram.main current
terraform import coolify_notification_webhook.main current
terraform import coolify_notification_pushover.main current
terraform import coolify_notification_ntfy.main current
terraform import coolify_instance_email_settings.main current
```

Notification channels require Coolify >= v4.3.0. `coolify_instance_email_settings`
requires Coolify >= v4.3.10 and a root-team token. On destroy, these resources **disable** the channel
(`enabled = false` or email SMTP/Resend off); they do not delete Coolify-side
webhook URLs or secrets. Keep secrets in configuration after import (see table below).

### Compound Import Format (Recommended for Applications, Databases, and Services)

Applications, databases, and services support an extended compound import format
that populates `project_uuid`, `server_uuid`, and `environment_name` automatically:

```bash
# Format: project_uuid:server_uuid:environment_name:resource_uuid
terraform import coolify_application.api \
  <project-uuid>:<server-uuid>:production:<app-uuid>

terraform import coolify_database_postgresql.db \
  <project-uuid>:<server-uuid>:production:<db-uuid>

terraform import coolify_service.plausible \
  <project-uuid>:<server-uuid>:production:<service-uuid>
```

This avoids a follow-up apply for `project_uuid`, `server_uuid`, and
`environment_name` (Coolify GET does not return the UUIDs). The simple UUID
format still imports. Setting `project_uuid` or `server_uuid` in configuration
after that import stores the value in place. It does not destroy the resource.
`environment_name` is set to `production` on a simple import. A different name
still forces a new resource, which for a database deletes data. Use the
compound form when the environment is not `production`. Setting
`environment_uuid` after either import form stores that UUID in place and
clears `environment_name` from state. It does not destroy the resource, and
it does not move the resource to another environment. Changing a stored
`environment_uuid` later forces a new resource.

`destination_uuid` is not part of either import form. Coolify GET returns a
numeric destination id, not the UUID. Leave the attribute unset unless you
know the value. Setting it after import stores it in place. Changing a stored
value later forces a new resource.

-> **Warning:** The `server_uuid` segment must be the server that actually hosts
the resource. Coolify GET responses often omit `server_uuid`, so a wrong value
is not corrected on refresh. On replace, Terraform would recreate the resource
on the wrong server. Compound import for applications, databases, and services
validates membership via `GET /servers/{server_uuid}/resources` and fails if
the resource is not listed on that server.

The `coolify_github_app` resource uses the **GitHub App ID** (shown as "App Id" in the Coolify UI under Sources), not a UUID or internal database ID:

```bash
terraform import coolify_github_app.my_app 12345
```

GitLab Apps import by Coolify numeric id (or UUID when Coolify returns one):

```bash
terraform import coolify_gitlab_app.my_app 7
```

Team tags and cloud-init scripts import by UUID. Server control-plane resources import by server UUID:

```bash
terraform import coolify_tag.frontend <tag-uuid>
terraform import coolify_cloud_init_script.bootstrap <script-uuid>
terraform import coolify_server_proxy.main <server-uuid>
terraform import coolify_server_log_drain.main <server-uuid>
terraform import coolify_server_cloudflare_tunnel.main <server-uuid>
terraform import coolify_server_sentinel.main <server-uuid>
terraform import coolify_server_docker_cleanup.main <server-uuid>
```

Resources with composite IDs:

```bash
# Database backup: database_uuid:backup_id
terraform import coolify_database_backup.daily <db-uuid>:<backup-id>

# Environment variable: type:parent_uuid:env_var_uuid
terraform import coolify_environment_variable.db_url application:<app-uuid>:<env-uuid>
terraform import coolify_environment_variable.redis service:<svc-uuid>:<env-uuid>
terraform import coolify_environment_variable.pg_pass database:<db-uuid>:<env-uuid>

# Scheduled task: type:parent_uuid:task_uuid
terraform import coolify_scheduled_task.backup application:<app-uuid>:<task-uuid>
terraform import coolify_scheduled_task.check service:<svc-uuid>:<task-uuid>

# Resource tag: resource_type:resource_uuid:tag_uuid
terraform import coolify_resource_tag.app application:<app-uuid>:<tag-uuid>

# Extra application destination: application_uuid:destination_uuid
terraform import coolify_application_destination.extra <app-uuid>:<destination-uuid>

# Shared environment variable: scope:...:env_id
terraform import coolify_shared_environment_variable.team team:<env-id>
terraform import coolify_shared_environment_variable.proj project:<project-uuid>:<env-id>
terraform import coolify_shared_environment_variable.env environment:<project-uuid>:<env-name>:<env-id>
terraform import coolify_shared_environment_variable.srv server:<server-uuid>:<env-id>

# Persistent storage: type:parent_uuid:storage_uuid
terraform import coolify_storage.data application:<app-uuid>:<storage-uuid>
terraform import coolify_directory_mount.example application:<application_uuid>:<storage_uuid>
terraform import coolify_storage.vol service:<svc-uuid>:<storage-uuid>
terraform import coolify_storage.pgdata database:<db-uuid>:<storage-uuid>

# Storage backup schedule: application|service|database:parent_uuid:storage_uuid
# Coolify has no GET for the schedule. Import only sets parent + storage UUID.
terraform import coolify_storage_backup.app_data application:<app-uuid>:<storage-uuid>
terraform import coolify_storage_backup.svc_data service:<svc-uuid>:<storage-uuid>
terraform import coolify_storage_backup.db_data database:<db-uuid>:<storage-uuid>

# Deployment: application_uuid:deployment_uuid
terraform import coolify_deployment.web <app-uuid>:<deployment-uuid>

# Environment: project_uuid:environment_name
terraform import coolify_environment.staging <project-uuid>:staging

# Bulk environment variables: resource_type/resource_uuid
terraform import coolify_envs_bulk.app application/<app-uuid>
terraform import coolify_envs_bulk.db database/<db-uuid>

# Backup execution: database_uuid:backup_uuid:execution_uuid
terraform import coolify_backup_execution.old <db-uuid>:<backup-uuid>:<exec-uuid>
```

~> **Important:** Application imports default to `environment_name = "production"`. If your
application is in a different environment, set `environment_name` in your `.tf` file to match
**before** running `terraform plan`, otherwise Terraform will propose replacing the resource.
This applies to all 5 application types: `coolify_application`, `coolify_application_docker_image`,
`coolify_application_dockerfile`, `coolify_application_github_app`, and `coolify_application_private_git`.
After import, `domains` is the portless URL Coolify returns. If your
configuration includes a container port, the next apply puts that port
back in state. `domain_port_overrides` stays null because Coolify hides
it on GET. Leave it out of `.tf`.

## Known Limitations

The Coolify API does not return all fields in its GET responses. After
importing a resource, the following fields may be missing from state and
must be set in your `.tf` configuration before running `terraform plan`:

| Resource Type | Fields the API may not return |
|---|---|
| `coolify_database_postgresql` | `postgres_password`, `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_database_mysql` | `mysql_password`, `mysql_root_password`, `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_database_mariadb` | `mariadb_password`, `mariadb_root_password`, `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_database_mongodb` | `mongo_initdb_root_password`, `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_database_clickhouse` | `clickhouse_admin_password`, `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_database_redis`, `coolify_database_keydb`, `coolify_database_dragonfly` | `project_uuid`, `server_uuid`, `environment_name` |
| All applications | `project_uuid`, `server_uuid`, `environment_name` |
| `coolify_application_private_git` | `private_key_uuid` (Coolify stores only the linked `private_key_id`, so import cannot reconstruct the original UUID) |
| `coolify_application_github_app` | `github_app_uuid` (Coolify stores the linked GitHub App as `source_id`/`source_type`, so import cannot recover the original UUID) |
| `coolify_service` | `project_uuid`, `server_uuid`, `environment_name`, `type` |
| `coolify_server` | `private_key_uuid` (Coolify stores only the linked `private_key_id`, so import cannot reconstruct the original UUID) |
| `coolify_server_sentinel` | `sentinel_token` (GET typically hides it; keep it in configuration before the first `terraform plan`). `sentinel_custom_url` is seeded when GET returns a non-empty value; keep it in configuration if GET still omits it |
| `coolify_server_hetzner` | `cloud_provider_token_uuid`, `server_type`, `location`, `image`, `private_key_uuid`, `hetzner_ssh_key_ids`, `hetzner_firewall_ids`, `hetzner_network_ids`, `cloud_init_script`, `enable_ipv4`, `enable_ipv6`, `enable_backups`, `instant_validate` (Hetzner-specific fields are only sent at creation time and not returned by the server GET endpoint) |
| `coolify_server_hostinger` | `cloud_provider_token_uuid`, `item_id`, `data_center_id`, `template_id`, `public_key_ids`, `post_install_script_id`, `enable_backups`, `instant_validate`, `private_key_uuid` (purchase fields are only sent at creation and are not returned by the server GET). Import does not cancel or recreate the Hostinger VPS until a purchase field changes |
| `coolify_service_application` | Import id is `service_uuid/uuid`. `force_domain_override` is a Terraform PATCH query flag, not a stored field |
| `coolify_environment_variable` | `value` (sensitive value is not reliably returned on import; keep it in configuration before the first `terraform plan`) |
| `coolify_deployment` | `triggers`, `wait_for_completion` (Terraform-only behavior controls, not persisted by the Coolify API) |
| `coolify_environment` | `description` (stored in Terraform state only; not returned by the API) |
| `coolify_github_app` | `client_secret`, `webhook_secret`, `private_key_uuid` (`client_secret` and `private_key_uuid` are write-only, and `webhook_secret` is not reliably returned after create/import, including provider-generated values when omitted on create) |
| `coolify_cloud_token` | `token` (write-only, may not be returned by the API) |
| `coolify_private_key` | `private_key` (requires API token with `root` or `read:sensitive` permission; hidden otherwise) |
| `coolify_notification_discord`, `coolify_notification_slack`, `coolify_notification_webhook` | `webhook_url` (Coolify may omit unless the token has `read:sensitive` or root; preserve in configuration) |
| `coolify_notification_telegram` | `token`, `chat_id`, thread id fields (sensitive; may be omitted without `read:sensitive`) |
| `coolify_notification_pushover` | `user_key`, `api_token` (sensitive; may be omitted without `read:sensitive`) |
| `coolify_notification_ntfy` | `url`, `topic`, `token`, `username`, `password` (sensitive; may be omitted without `read:sensitive`). Requires Coolify >= v4.8.0. |
| `coolify_notification_gotify` | `url` and `token` (sensitive; may be omitted without `read:sensitive`). Changing `url` without `token` in config clears the token on the server. Preview / next only. Stable 4.7.11 returns 404. |
| `coolify_notification_email` | SMTP/Resend passwords and API keys (sensitive; may be omitted without `read:sensitive`) |
| `coolify_instance_email_settings` | SMTP/Resend passwords and API keys (sensitive; may be omitted without `read:sensitive`) |
| Database backups | `database_uuid`, `s3_storage_uuid` when `save_s3 = true` |
| `coolify_storage_backup` | Coolify has no GET for the schedule. Import id is `application\|service\|database:<parent>:<storage>` and only sets parent + storage UUID. `frequency` is required; set it (and other schedule fields) to match the live schedule before apply. First apply PUTs HCL over the live schedule. |

If these fields are missing, `terraform plan` will either show a diff
or propose replacing the resource. Set them in your config to match
your actual Coolify setup.

For `coolify_application_github_app`, import cannot reconstruct
`github_app_uuid` from the API (GET omits it). After import, set
`github_app_uuid` in your `.tf` file to the real GitHub App UUID
before the first apply. A plan that fills a null imported UUID
destroys and recreates the application. Do not apply that replace
to "fix" a missing UUID.

Additionally, Coolify normalizes some input values:

| Field | What Coolify does |
|---|---|
| `git_repository` | Strips `https://github.com/` prefix (e.g. `https://github.com/org/repo` becomes `org/repo`). The provider reconstructs the full URL on import. |
| `docker_image` | Strips image tags (e.g. `redis:7-alpine` becomes `redis`, `nginx:latest` becomes `nginx`). The provider cannot reconstruct the original tag; expect a one-time diff after import. |
| `dockerfile_location` | For `coolify_application_dockerfile`: base64-encoded Dockerfile content (not a file path); not returned on GET. For other app types: a file path relative to the repository root. |
| `dockerfile` | Create-only inline Dockerfile for git-backed apps. GET often omits it (sensitive), so imported state is empty. Re-supply it in HCL or omit it. Do not apply an in-place fill after import; changing the value replaces the application. |
| `ports_exposes` | May be overridden by Coolify for Dockerfile apps (e.g. returns `80` instead of configured `3000`) |
| Storage `name` | Coolify prepends the application UUID (e.g. `my-vol` becomes `{app-uuid}-my-vol`) |

The provider handles most of these normalizations automatically by
preserving your configured values when Coolify returns a normalized
form. After `terraform import` you may see a one-time diff on the
first `terraform plan` because the imported state uses the API values.

## Workflow

1. Write the resource block in your `.tf` file
2. Run `terraform import <resource>.<name> <id>`
3. Run `terraform plan` to see what Terraform detects
4. Fill in required attributes not stored in state (see above)
5. Run `terraform plan` again to confirm no changes

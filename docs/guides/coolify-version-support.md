---
page_title: "Coolify Version Support"
subcategory: "Getting Started"
description: |-
  What works on Coolify 4.1, 4.2, 4.3, 4.4, 4.5, and 4.6 with this provider: resources, fields, and version-gate behavior.
---

# Coolify Version Support

This guide answers: **which Coolify version do I need for each resource and field?**

For Coolify HTTP routes the provider does not wrap (clone, rollback, log
streams, one-shot backup run, nested compose apps), see
[API Coverage](https://github.com/coolify-terraform/terraform-provider-coolify/blob/main/API_COVERAGE.md)
on GitHub. That page lists each skip class and **what to use instead**.

The provider hard-requires Coolify **v4.1.0 or later** on every `terraform plan` /
`terraform apply`. Within that floor, some APIs only exist on newer Coolify
lines. The provider still configures against older supported instances, but it
**withholds** writes that would 422 and emits a **plan warning** when you set
those attributes.

-> **Check your instance** (see also [Installation](installation)):

```hcl
data "coolify_version" "current" {}

output "coolify_version" {
  value = data.coolify_version.current.version
}
```

## Support model at a glance

| Coolify | Provider behavior |
|---------|-------------------|
| **&lt; 4.1.0** | Configure fails. Upgrade Coolify. |
| **4.1.x** | Core resources work. Version-gated 4.2/4.3 attributes stay in state if set, but are **not sent** on write (plan warning). |
| **4.2.x** | 4.2 resources and application settings writes work. 4.3-only attributes still withheld with a plan warning. |
| **≥ 4.3.0** | 4.3 application settings, `noindex_domains`, notification channels, S3, volume backup schedules, GPU/log-drain, etc. |
| **≥ 4.3.10** | Instance email settings and `smtp_ehlo_domain` on team email notifications (email/SMTP floor). |
| **≥ 4.3.15** | Preview domain PATCH, hidden `domain_port_overrides` (GET omits it), restart-limit fields. |
| **≥ 4.3.18** | `missing_backup_notification_days` on `coolify_database_backup` (0 disables alerts). GET-only `last_execution_at` and `missing_backup_notification_sent_at`. |
| **≥ 4.5.0** | `POST /api/v1/enable` is gone. `coolify_api_settings` with `enabled = true` leaves the API unchanged. `enabled = false` still disables it. Turn the API back on in the Coolify UI. Destroy does not re-enable the API. `coolify_server_hostinger` and the Hostinger catalog data sources require this version. `coolify_service_application` can send `is_permanent_redirect_enabled` and `traefik_certificate_resolver`. |
| **≥ 4.5.1** | `coolify_s3_storage.use_path_style_endpoint`, `coolify_server_log_drain.logdrain_axiom_domain`, and application `rolling_update_drain_seconds` are sent. Older instances keep those values in state and do not send them. Highlight log drain columns are gone, so the read-only server attributes are null. Also sent from this version: application `include_coolify_default_variables` and `is_container_label_readonly_enabled`, service `include_coolify_default_variables`, service application `redirect`, server proxy `proxy_error_page`, database backup `disable_local_backup`, and server `wildcard_domain`, `server_timezone`, and `backup_compression_cpu_percentage`. |
| **≥ 4.6.0** | Application `git_https_username` and `git_https_password` are sent. `coolify_integration_token` can read, update, and delete tokens. `coolify_secret_manager_source` links an application, service, or database to a Doppler, Infisical, or Vault token. v4.6-rc.1 does not accept those writes. |
| **≥ 4.7.0** | Image scanning, Gitea application create, and the vulnerability and Gitea app reads. Older instances error on those reads. |

Pinned API contract today: Coolify **v4.6.0** (`testdata/contracts/coolify-v4.json`).
Tag extracts through `coolify-v4.6.0.json` match those git tags. Tag v4.5.0 removed
`POST /api/v1/enable`. The provider still calls that route on older instances, and it
still configures against Coolify 4.1.0 and later. Writes that landed after 4.4.2 stay
version-gated, so an older instance does not receive keys it rejects.
Coolify 4.3.6 and 4.3.7 match 4.3.5. From 4.3.8, nested compose service apps
accept `is_force_https_enabled` on `PATCH /services/{uuid}/applications/{app_uuid}`.
`coolify_service_application` configures that application and omits
`is_force_https_enabled` before v4.3.8. Databases, logs, and
start/stop/restart on the same prefix stay out of Terraform.
v4.3.10 adds instance-wide SMTP settings (`GET`/`PATCH /settings/email`) and
`smtp_ehlo_domain` on team email notifications. Tags v4.3.15 through v4.3.17
add restart-limit GET fields, a hidden `domain_port_overrides` column (GET omits it), notification
`restart_limit_reached_*` writes, and `PATCH` preview domains on
`coolify_application_preview`. Tag v4.3.18 adds
`missing_backup_notification_days` on database backup create/update.
Tag v4.3.19 adds `max_restart_count` on that same service-application
PATCH. The provider omits it before v4.3.19 and on v4.4-rc.1. Tags v4.3.20 and v4.3.21 add no public routes
or allow-list fields. v4.3.21 sets the Application `max_restart_count` model
default to `0` (disable the limit); tags through v4.3.20 keep the column
default of `10`. Tag v4.3.23 adds Server `sentinel_waiting_since` (runtime,
not in schema) and `GET /applications/{uuid}/previews/{pull_request_id}/logs`
(log stream, not a resource).
Coolify **4.4 tip** (not tag v4.3.23, not `v4.4-rc.1`) replaces server
`is_build_server` writes with `server_role`, adds application
`custom_container_name_prefix`, and adds Sentinel GeoIP/traffic settings.
`v4.4-rc.1` was cut before the 4.3.15 restart-limit fields and before the
4.3.18 backup notification field. The provider remains usable on 4.1.0+
for the common surface.

## Resources and data sources by Coolify version

### Always available (Coolify ≥ 4.1.0)

Core lifecycle, apps, databases, services, env vars, keys, projects, Hetzner
cloud tokens, GitHub Apps, scheduled tasks, storage volumes, deployments,
teams, and most list/single data sources.

| Resource / data source family | Notes |
|-------------------------------|--------|
| `coolify_project`, `coolify_environment` | |
| `coolify_server`, `coolify_server_hetzner` | Hetzner provision path (`coolify_server_validate` needs 4.2+) |
| `coolify_application*` (public, docker image, dockerfile, private git, github app) | Some **attributes** need 4.2/4.3 (see below) |
| `coolify_application_preview` | Non-empty `domains` / `docker_compose_domains` need Coolify >= v4.3.15 (hard apply error on older). `force_domain_override` alone does not PATCH. |
| Eight database engines + `coolify_database_backup`, `coolify_backup_execution` | Core CRUD works on 4.1+. Some optional settings exist only on newer Coolify lines; omit attributes you do not need so plans stay empty on older instances. |
| `coolify_service`, `coolify_storage` | |
| `coolify_environment_variable`, `coolify_envs_bulk` | |
| `coolify_private_key`, `coolify_github_app` | |
| `coolify_cloud_token`, `coolify_cloud_token_validate` (Hetzner and generic) | |
| `coolify_scheduled_task` | |
| `coolify_deployment`, `coolify_resource_action` | |
| `coolify_team` / teams | |
| `coolify_version` | Read instance version |
| Most list/single data sources without a version note in the README | |

### Requires Coolify ≥ 4.2.0

| Resource / data source | Role |
|------------------------|------|
| `coolify_destination` / `coolify_destinations` | Docker network destinations |
| `coolify_server_validate`, `coolify_server_validation` | Provider uses POST validate; 4.1.x only exposes GET |
| `coolify_api_settings` | Needs Coolify >= 4.2.0. Before 4.5.0 the provider posts `/enable` (4.1.x only exposes GET). On 4.5.0 and later, `enabled = true` does not call that route. `enabled = false` still posts `/disable`. MCP enable alone is older. |
| `coolify_server_digitalocean` | Provision DO droplets into Coolify |
| `coolify_server_vultr` | Provision Vultr instances into Coolify |
| `coolify_digitalocean_*` data sources | regions, sizes, images, ssh_keys |
| `coolify_vultr_*` data sources | regions, plans, os, ssh_keys |
| `coolify_hetzner_firewalls` / `coolify_hetzner_networks` | List existing Hetzner firewalls and private networks |
| `hetzner_firewall_ids` / `hetzner_network_ids` on `coolify_server_hetzner` | Attach existing Hetzner firewalls and networks at create time |

On Coolify 4.5.0 and later, `coolify_api_settings` cannot turn the REST API on.
Coolify removed `POST /api/v1/enable`. `enabled = true` leaves the API as it is.
`enabled = false` still disables the API. Turning it back on is done in the
Coolify UI. Changing `enabled` from false to true returns an error and does
not save `enabled = true`. After the API is on again, remove the resource
from state and apply with `enabled = true`. Destroy re-enables the API only
on Coolify before 4.5.0. On 4.5.0 and later, destroy leaves a disabled API off.

A provider release from before this change still posts `/enable` when
`enabled` is true, including the default. That call fails on Coolify 4.5.0.

`destination_uuid` on app, database, or service create works on Coolify 4.1.0+.
Managing destinations as `coolify_destination` (and multi-destination servers)
needs Coolify >= 4.2.0; see [Connecting Resources](connecting-resources).

### Requires Coolify ≥ 4.3.0

| Resource / data source | Role |
|------------------------|------|
| `coolify_storage_backup` | Scheduled volume/directory backups (VolumeBackups API, [coollabsio/coolify#10946](https://github.com/coollabsio/coolify/pull/10946)) |
| `coolify_s3_storage` / `coolify_s3_storages` | Manage and list S3-compatible storage configurations (database backup targets) |
| `coolify_s3_storage_validate` | POST validate S3 connectivity (after credential rotation) |
| `coolify_notification_discord` | Team Discord notification settings |
| `coolify_notification_slack` | Team Slack notification settings |
| `coolify_notification_email` | Team email (SMTP/Resend) notification settings |
| `coolify_instance_email_settings` | Instance-wide SMTP/Resend resource and data source (`GET`/`PATCH /settings/email`). **Requires Coolify >= v4.3.10** and a root-team token. |
| `coolify_notification_telegram` | Team Telegram notification settings |
| `coolify_notification_webhook` | Team generic webhook notification settings |
| `coolify_notification_pushover` | Team Pushover notification settings |
| `coolify_server_sentinel` | Sentinel host metrics agent (GET/PATCH `/servers/{uuid}/sentinel`) |
| `coolify_environment` `description` | Create still works on 4.1.x without description; PATCH description is 4.3.0+ |

Coolify 4.3 also added instance SSO (Authentik, Zitadel, Clerk) in the UI.
Those login providers have no public API routes in the contract, so this
provider cannot manage them.

Server host version probes (`compose_version`, `docker_version`, and `*_checked_at`)
on `coolify_server` / cloud server resources and `coolify_server` / `coolify_servers`
data sources are populated on Coolify **≥ 4.3.2** after Coolify probes the host.
Empty on older instances.

Volume-backup CPU share (`backup_compression_cpu_percentage`) is present on
GET from Coolify **≥ 4.3.3** and empty on older instances. Writing it, along
with `wildcard_domain` and `server_timezone`, requires Coolify **≥ 4.5.1**.
On older instances a configured value stays in state and is not sent.

Project icon attributes (`icon_path`, `icon_storage_type`) are computed on
`coolify_project` and `data.coolify_project` from GET `/projects/{uuid}` on
Coolify **≥ 4.3.3**. They are not writable and are omitted from
`GET /projects` (list). Empty on older instances.

`domain_port_overrides` is computed on application resources and
`data.coolify_application`. Coolify **>= v4.3.15** stores the map and
hides it on GET, so the attribute stays null. It is also null on v4.3.14
and earlier. It is not on `data.coolify_applications` and is not writable.
An explicit port in `domains` stays in state.

`coolify_application_preview` can PATCH preview domains
(`domains` / `docker_compose_domains` / `force_domain_override`) on
Coolify **>= v4.3.15**. Omit those attributes on older instances.

## Application attributes by Coolify version

Application resources share one schema. Attributes that Coolify only accepts
from a given version are **version-gated on write**:

1. Values remain in Terraform state if you set them.
2. The client **omits** them from POST/PATCH when the instance is too old.
3. Plan/apply emits a warning listing the attributes (see
   [Common Errors](common-errors#coolify-version-cannot-write-some-application-settings)).

### Writes require Coolify ≥ 4.2.0

| Terraform attribute | API JSON key |
|---------------------|--------------|
| `is_preview_deployments_enabled` | `is_preview_deployments_enabled` |
| `use_build_secrets` | `use_build_secrets` |
| `is_git_submodules_enabled` | `is_git_submodules_enabled` |
| `is_git_lfs_enabled` | `is_git_lfs_enabled` |
| `is_git_shallow_clone_enabled` | `is_git_shallow_clone_enabled` |
| `disable_build_cache` | `disable_build_cache` |
| `inject_build_args_to_dockerfile` | `inject_build_args_to_dockerfile` |
| `include_source_commit_in_build` | `include_source_commit_in_build` |
| `is_env_sorting_enabled` | `is_env_sorting_enabled` |
| `is_pr_deployments_public_enabled` | `is_pr_deployments_public_enabled` |
| `stop_grace_period` | `stop_grace_period` |
| `docker_images_to_keep` | `docker_images_to_keep` |
| `is_gzip_enabled` | `is_gzip_enabled` |
| `is_stripprefix_enabled` | `is_stripprefix_enabled` |
| `is_raw_compose_deployment_enabled` | `is_raw_compose_deployment_enabled` |

### Writes require Coolify ≥ 4.3.0

| Terraform attribute | API JSON key |
|---------------------|--------------|
| `is_log_drain_enabled` | `is_log_drain_enabled` |
| `is_gpu_enabled` | `is_gpu_enabled` |
| `gpu_driver` | `gpu_driver` |
| `gpu_count` | `gpu_count` |
| `gpu_device_ids` | `gpu_device_ids` |
| `gpu_options` | `gpu_options` |
| `is_consistent_container_name_enabled` | `is_consistent_container_name_enabled` |
| `custom_internal_name` | `custom_internal_name` |
| `noindex_domains` | `noindex_domains` (list of domain URLs) |
| `max_restart_count` | `max_restart_count` |

### Writes require Coolify ≥ 4.4 (not v4.4-rc.1)

| Terraform attribute | API JSON key |
|---------------------|--------------|
| `custom_container_name_prefix` | `custom_container_name_prefix` |

`coolify_database_sqlite` and `coolify_server_docker_registry` exist only on
Coolify 4.4 tip. `server_disk_usage_notification_interval_hours` on server
resources uses the same floor (1-720 hours, Coolify default 24). Tag v4.3.23
and `v4.4-rc.1` reject those writes. `missing_backup_notification_days` on
`coolify_storage_backup` needs Coolify >= v4.4.1 (tag v4.4.0 does not accept
the key). GitHub App `actions`,
`organization_self_hosted_runners`, `webhook_events`, and `runner_group_id`
are read-only on 4.4 tip. The public GitHub App create and update APIs do
not accept them.

`server_role` on `coolify_server` / cloud server resources and
`traffic_topn`, `traffic_sample_threshold`, `traffic_retention_1h_days`,
`traffic_retention_1d_days`, `is_geoip_enabled`, `geoip_refresh_days`,
and `geoip_maxmind_license_key` on `coolify_server_sentinel` use the same
4.4-tip floor. `coolify_server_sentinel.traffic_ip_mode` needs Coolify >= v4.4.2.
On 4.4, `is_build_server = true` is sent as
`server_role = build`. Turning that flag off sends `server_role = both`.
A create that leaves the flag false omits `server_role` (Coolify's
default is `both`, and some version strings still 422 the key).
An explicit `server_role` wins. Tag v4.3.23 and `v4.4-rc.1` still write
`is_build_server`.

### Requires Coolify >= 4.4.0 (not a 4.4 release candidate)

`coolify_directory_mount` creates an application directory bind. Empty,
`4.3.0`, older than 4.4.0, and unparseable version strings are refused.
That is not `SupportsCoolify44Tip`, which treats an empty version and
`4.3.0` as current enough. `4.4.0-rc.1` and `v4.4-rc.1` are refused.
`4.8.0-rc.1` and a main-channel `4.7.13.YYYYMMDD.N` are allowed.

The token needs `read` (refresh), `write` (create and update), and
`deploy` or `root` (every accepted `fs_path` is outside the application
directory). Destroy on Coolify >= 4.6.0 also needs `delete`. On 4.4.0
through 4.5.3 the contract still gates that DELETE with `write`.

### Matrix (application write gates)

| Attribute group | 4.1.x | 4.2.x | ≥ 4.3.0 | ≥ 4.4 tip |
|-----------------|-------|-------|---------|-----------|
| Core app fields (name, domains, build, limits, health checks, …) | Yes | Yes | Yes | Yes |
| 4.2 settings / preview / build secrets (table above) | State only; no write | Yes | Yes | Yes |
| 4.3 settings + `noindex_domains` | State only; no write | State only; no write | Yes | Yes |
| `custom_container_name_prefix` | State only; no write | State only; no write | State only; no write | Yes |
| `traefik_certificate_resolver` | Omitted unless set | Omitted unless set | Omitted unless set | Omitted unless set |

`traefik_certificate_resolver` on application resources and
`coolify_server_proxy` landed on Coolify main after tag v4.4.6. That tag
and current main both report version 4.4.6, so the provider cannot tell
them apart from the version string. The JSON key is left out unless you
set the attribute. Setting it on tag v4.4.6 or older returns 422. On an
application, null uses the server setting. `none` turns the resolver off.

### Requires Coolify ≥ 4.5.0

| Resource / attribute | Role |
|----------------------|------|
| `coolify_server_hostinger` | Purchase a Hostinger VPS and register it. On an older reported version, create fails before POST. An empty provider version still sends the request. Destroy deletes the Coolify server only. The VPS keeps billing in hPanel. |
| `coolify_hostinger_data_centers`, `coolify_hostinger_catalog`, `coolify_hostinger_templates`, `coolify_hostinger_ssh_keys`, `coolify_hostinger_post_install_scripts` | Read Hostinger locations, plans, templates, SSH keys, and post-install scripts through Coolify. |
| `is_permanent_redirect_enabled` and `traefik_certificate_resolver` on `coolify_service_application` | Sent on Coolify >= 4.5.0. Older instances keep the values in state and do not send them. |

### Requires Coolify ≥ 4.5.1

| Resource / attribute | Role |
|----------------------|------|
| `use_path_style_endpoint` on `coolify_s3_storage` | Path-style URLs (`endpoint/bucket`). On create, leaving it unset lets Coolify pick false for Alibaba Cloud OSS, Tencent Cloud COS, and Volcengine TOS, and true for other endpoints. Removing the attribute later does not clear a stored value. Older instances keep a configured value in state and do not send it. |
| `logdrain_axiom_domain` on `coolify_server_log_drain` | Axiom edge domain. On create, leaving it unset lets Coolify use `us-east-1.aws.edge.axiom.co`. Removing the attribute later does not clear a stored value. Older instances keep a configured value in state and do not send it. |
| `rolling_update_drain_seconds` on applications | Seconds to wait after the new container is healthy before old containers stop. `0` turns the wait off. On create, leaving it unset lets Coolify use `5`. Removing the attribute later does not clear a stored value; set `5` to restore that default, or `0` to turn the wait off. Older instances, including v4.5.0, keep a configured value in state and do not send it. |
| `include_coolify_default_variables` on applications and `coolify_service` | Include Coolify's default environment variables. Older instances keep a configured value in state and do not send it. |
| `is_container_label_readonly_enabled` on applications | Mark generated container labels read-only. Coolify's stored default is true. Older instances keep a configured value in state and do not send it. |
| `redirect` on `coolify_service_application` | Domain redirect mode: `www`, `non-www`, or `both`. Older instances keep a configured value in state and do not send it. |
| `proxy_error_page` on `coolify_server_proxy` | Custom HTML for unknown hosts and maintenance. An empty string restores the default page. At most 1 MiB. Older instances keep a configured value in state and do not send it. |
| `disable_local_backup` on `coolify_database_backup` | Delete the local file after the S3 upload. Only valid when `save_s3` is true. Older instances keep a configured value in state and do not send it. |
| `wildcard_domain`, `server_timezone`, and `backup_compression_cpu_percentage` on servers | Writable server settings. CPU share accepts 25, 50, 75, or 100. Timezone is an IANA name. Wildcard domain is an http or https URL. Older instances keep configured values in state and do not send them. |
| Highlight log drain fields on servers | Read-only. Coolify 4.5.1 drops the columns. Older instances still return them. On 4.5.1 and later the provider stores null. |

### Requires Coolify ≥ 4.6.0

| Resource / attribute | Role |
|----------------------|------|
| `git_https_username` and `git_https_password` on applications | HTTPS Git credentials for a private repository that is not a GitHub App. The password is not returned on read. 4.6 release candidates keep a configured value in state and do not send it. |
| `coolify_integration_token` | Cloudflare, Doppler, Infisical, and Vault tokens. Create checks the secret with that provider. The secret and metadata are not returned. `POST .../sync-zones` stays an operator action. |
| `coolify_secret_manager_source` | Links one application, service, or database to a Doppler, Infisical, or Vault token. The credential stays on `coolify_integration_token`. `{{vault.KEY}}` references stay on `coolify_environment_variable`. |

### Requires Coolify ≥ 4.7.7

| Resource / attribute | Role |
|----------------------|------|
| `public_ipv4` and `public_ipv6` on servers | Public addresses DNS checks and DNS records use when Coolify reaches the server over a private network. IPv6 is stored in the compressed form Coolify saves, for example `2001:db8::10`. Omit the attribute, or set it to null, to remove a stored address on the next apply. Setting or clearing either attribute on localhost (`host.docker.internal` or the Coolify host) fails the apply, because Coolify ignores the write and still returns success. Changing the server IP to `host.docker.internal` in the same apply clears the address first. Stable v4.7.7 and the 4.8.0-alpha nightly accept them. v4.7.6 and older fail the apply when either attribute is set. |
| `delete_backups` on applications, databases, and `coolify_service` | On destroy, also delete storage backups on the server and on S3. Database and service deletes also delete database backups. Default `false` is omitted from the request. v4.7.6 ignores the query, so `true` fails destroy on older instances instead of leaving the backups behind. Stable v4.7.7 and the 4.8.0-alpha nightly accept `true`. |
| `remove_resources_from_server` on `coolify_server` | On destroy, with force delete, also remove containers, volumes, and files from the machine. Set `false` to delete the Coolify records and leave the workloads running. Default `true` matches Coolify and is omitted from the request. `false` requires Coolify v4.7.7 or newer, including the 4.8.0-alpha nightly. v4.7.6 fails destroy when `false` is set. Cloud server resources do not expose this attribute and keep the default. |

### Requires Coolify ≥ 4.7.0

| Resource / attribute | Role |
|----------------------|------|
| `coolify_application_gitea_app` | Create an application from a private Gitea app (`POST /applications/private-gitea-app`). `gitea_app_uuid` is required on that resource. `git_repository` may be `owner/name` or an HTTPS URL on that Gitea host. Coolify stores `owner/name`, and the provider keeps the URL you set. Public Git and GitHub App applications can set `gitea_app_uuid` when switching the source. Docker image, Dockerfile, and private deploy-key applications cannot. Do not set it together with `github_app_uuid`. |
| `coolify_gitea_apps` | Lists Gitea sources for the token's team, including system-wide sources. `uuid` is the value to pass as `gitea_app_uuid`. Client secrets, access tokens, refresh tokens, and webhook secrets are not read into state. The route does not exist before v4.7.0, so the read fails on older instances. |
| `coolify_vulnerabilities` | Lists applications, services, and databases on the team with their stored image-scan status, worst first. Optional `status` limits the request. The route does not exist before v4.7.0. |
| `coolify_resource_vulnerabilities` | Reads findings, scanned images, and security status for one application, service, or database. Set exactly one parent UUID. Omitted `page` and `per_page` leave Coolify's defaults (page 1, 50 findings) out of the query. The routes do not exist before v4.7.0. |
| `include_network_hosts_in_build`, `is_auto_cancel_queued_deployments_enabled`, `is_auto_cancel_building_deployments_enabled`, `is_image_scan_enabled` on applications | Application settings. Coolify defaults are true, true, false, and true. Older instances keep a configured value in state and do not send it. |
| `use_shell` on `coolify_scheduled_task` | Run the command with `sh -c`. Coolify's stored default is true. On older instances, false is rejected because the task would still run with a shell. true is kept in state and is not sent. `consecutive_failures`, `disabled_reason`, and `failing_since` are read-only. |
| `type`, `skip_tls_verification`, `private_key_uuid` on `coolify_s3_storage` | `type` is `s3`, `sftp`, `ftps`, or `webdav`. Changing type replaces the storage. Bucket and region are required for `s3` only. Coolify rejects those fields, path-style, and skip-tls on the other types. `private_key_uuid` is the SFTP login key. `sftp_host_key` is read-only. Older instances reject a type other than `s3`, and reject `skip_tls_verification = true` because Coolify still verifies the certificate. `false` is kept in state and is not sent. |
| `ssh_host_key` on `coolify_server` | Public key or known_hosts lines trusted at create. Later changes call `POST /servers/{uuid}/host-key/reset`. The raw key is not returned. `ssh_host_key_fingerprints` and `ssh_host_key_pending_fingerprints` are read-only. Cloud server resources do not expose this attribute. |
| `coolify_server_image_scanning` | Turn image scanning on or off for one server and read scanner state. The route does not exist before v4.7.0, so create fails on older instances. `image_scan_memory_mb` requires v4.7.2. `image_scan_cpus`, `image_scan_syft_timeout`, and `image_scan_grype_timeout` require v4.7.3. |
| `coolify_team_settings` | `scan_images_on_new_servers` for the team bound to the API token (`PATCH /team`). Older instances keep a configured value in state and do not send it. |
| `notification_from_address`, `notification_from_name`, `resend_from_address`, `resend_from_name` on `coolify_instance_email_settings` | Sender identity for instance mail and Resend. Sensitive. Older instances reject a configured value because Coolify would keep the previous sender. |
| `resend_from_address` and `resend_from_name` on `coolify_notification_email` | Sender identity for team Resend mail. Older instances reject a configured value because Coolify would keep the previous sender. |
| `smtp_host` on `coolify_notification_email` | Coolify resolves the host on PATCH and rejects a name that does not resolve. |
| `image_vulnerabilities` on notification channels | Send a notification when an image scan finds vulnerabilities. Telegram also has `thread_image_vulnerabilities`. On older instances, true is rejected because Coolify will not send those notifications. false is kept in state and is not sent. The Telegram thread id is kept in state and is not sent. |

### Requires Coolify ≥ 4.7.14

| Resource / attribute | Role |
|----------------------|------|
| `restore_previous_ip` on `coolify_server` | Set to true to call `POST /servers/{uuid}/previous-ip/restore`. Coolify puts back the IP address it replaced with a placeholder (`1.2.3.4`, `0.0.0.0`, or `::`) because the server stayed unreachable, then starts validation. The response message is `Previous IP address restored. Validation started.` The next read stores the restored IP. The call runs when the value changes to true. Set it to false, then true, to run it again. Do not set it on create. The flag only controls that call. A placeholder `ip` is not written over a stored non-placeholder address, including when the flag is set back to false. Set `ip` to a non-placeholder address to change it. Tag v4.7.13 does not have the route. Coolify >= v4.7.14 does. A main image reports `4.7.13.YYYYMMDD.N` (and that shape after a later tag) and is sent the call. The plain tag is not. Cloud server resources do not expose this attribute. |

### Requires Coolify ≥ 4.8.0

| Resource / attribute | Role |
|----------------------|------|
| `coolify_notification_ntfy` | Team Ntfy notification settings (`GET`/`PATCH /notifications/ntfy`). The route does not exist before v4.8.0, so create and read fail on older instances. |
| `coolify_notification_gotify` | Team Gotify notification settings (`GET`/`PATCH /notifications/gotify`). The routes exist on Coolify next, not on main. Stable `4.7.11` returns 404. A preview image can report `4.8.0-rc.1` before those routes are in the image, and that image also returns 404. The provider rejects the read and the write when the reported version is below `4.8.0`. Acceptance skips an image whose GET is an unmatched 404. |
| `is_build_server_sentinel_enabled` on `coolify_server_sentinel` | Run Sentinel while the server role is build. Coolify's stored default is false. The key is on Coolify next after 2026-12-22 and is not in tag v4.8.0-rc.2 or on main. Preview images still report 4.8.0-rc.2, so the provider sends the key when the reported version is at least v4.8.0 and the attribute is set. That tag returns an extra-key 422. Before v4.8.0 the apply fails before the request. |
| `custom_docker_build_options` on applications | Arguments passed to `docker build`, such as `--cache-from` and `--build-arg`. Coolify accepts a fixed option list and the placeholders `{{COOLIFY_BRANCH}}`, `{{COOLIFY_RESOURCE_UUID}}`, and `{{SOURCE_COMMIT}}`. Tag v4.8.0-rc.2 accepts the key. Older instances keep a configured value in state and do not send it. Coolify hides the stored value unless the token can read sensitive fields. |
| `coolify_storage_backup` read | `GET .../storages/{uuid}/backups` refreshes the schedule. Older instances keep the schedule from state and only check that the storage still exists. |

## Storage backup execution list

`data.coolify_storage_backup_executions` reads one page of runs for a volume backup schedule. The provider calls `GET .../storages/{storage_uuid}/backups/executions` on every reported version, including 4.8.x. A Coolify build that answers with an unmatched 404 does not serve the list. The read fails. It does not become an empty list. Git tag `v4.7.11` does not register the route. Current main reports `4.7.11` and does have the route. Tag `v4.8.0-rc.1` removed the route and tag `v4.8.0-rc.2` restored the same JSON. Acceptance skips when the probe 404 does not name a resource. That covers a preview image that lacks the controller, stable `latest`, and the 4.1.2 floor.

`coolify_service_application` configures an application the compose service already created. Fields that older Coolify accepts, such as `url` and `description`, are still sent. There is no DELETE for this object. Destroy drops Terraform state and leaves the container and its URL in place.

## What "does not work" means in practice

| Situation | What you see |
|-----------|----------------|
| Coolify &lt; 4.1.0 | Hard error on configure |
| Resource missing on that Coolify (e.g. storage backup on 4.2) | API 404/405/422 on apply |
| Version-gated application attribute on older Coolify | Plan **warning**; attribute not in API payload; no 422 from that field alone |
| You expected the withheld field to change Coolify | It will not until you upgrade Coolify (or remove the attribute) |

There is no silent "half apply" for whole resources: missing endpoints fail.
Application settings are special because older Coolify rejects the entire
PATCH if any disallowed field is present, so the provider strips them.

## Provider version vs Coolify version

| Topic | Guidance |
|-------|----------|
| Minimum Coolify for this provider | **4.1.0** |
| Recommended Coolify for every write this provider sends | **≥ 4.7.0** |
| Provider package versions | Current 0.1.x line targets Coolify 4.1+ and withholds newer fields on older instances |

Historical "0.2.x / 0.3.x min Coolify" rows in older docs referred to planned
provider lines; the published registry line remains **0.1.x** with a **4.1.0**
floor.

## How this stays accurate

Maintainers track version-dependent API fields with:

- Versioned contracts: `testdata/contracts/coolify-v4.*.json`
- `make contract-compat` and `KNOWN_VERSION_DEPENDENT` in
  `scripts/check-contract-compat.py`
- Write-key lists in `internal/client/version.go`
  (`ApplicationSettingsWriteJSONKeys`, `ApplicationSettingsV43WriteJSONKeys`)
- Hourly Coolify channel watch (CDN + tip source + tip contract drift)

If a resource or attribute docs say `Requires Coolify >= vX.Y.Z`, that string
is the operator-facing source of truth for that field; this guide summarizes
the cross-cutting sets.

## Related guides

- [Installation](installation): install, auth, hard version check
- [Common Errors](common-errors): plan warning text and fixes
- [Troubleshooting](troubleshooting): DEBUG logs for withheld writes
- [Day-2 Operations](day-two-operations): upgrading Coolify safely
- [API Contract Accuracy](api-contract-accuracy): source-derived contract vs OpenAPI

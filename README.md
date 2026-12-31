<p align="center">
  <img src="assets/logo.png" alt="Terraform Provider for Coolify" width="400">
</p>

# Terraform Provider for Coolify

[![Terraform Registry](https://img.shields.io/badge/Terraform%20Registry-coolify-844FBA?logo=terraform)](https://registry.terraform.io/providers/coolify-terraform/coolify/latest)
[![OpenTofu Registry](https://img.shields.io/badge/OpenTofu%20Registry-coolify-blue?logo=opentofu)](https://search.opentofu.org/provider/coolify-terraform/coolify)
[![CI](https://github.com/coolify-terraform/terraform-provider-coolify/actions/workflows/ci.yml/badge.svg)](https://github.com/coolify-terraform/terraform-provider-coolify/actions/workflows/ci.yml)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/13051/badge)](https://www.bestpractices.dev/projects/13051)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/coolify-terraform/terraform-provider-coolify/badge)](https://scorecard.dev/viewer/?uri=github.com/coolify-terraform/terraform-provider-coolify)
[![FOSSA Status](https://github.com/coolify-terraform/terraform-provider-coolify/actions/workflows/fossa.yml/badge.svg)](https://github.com/coolify-terraform/terraform-provider-coolify/actions/workflows/fossa.yml)
![Go Version](https://img.shields.io/github/go-mod/go-version/coolify-terraform/terraform-provider-coolify)
![License](https://img.shields.io/github/license/coolify-terraform/terraform-provider-coolify)

Provision Coolify with Terraform. Manage applications, databases, servers, backups, and environment variables from versioned HCL instead of clicking through the UI.

## Start Here

- [Quick Start](docs/guides/quickstart.md) -- deploy your first app in under 5 minutes
- [Installation](docs/guides/installation.md) -- install and configure the provider
- [Coolify Version Support](docs/guides/coolify-version-support.md) -- what works on Coolify 4.1, 4.2, and 4.3
- [API Coverage](API_COVERAGE.md) -- Coolify HTTP routes the provider wraps, and what to use when it does not
- [Examples](examples/) -- browse per-resource examples
- [Scenarios](examples/scenarios/) -- see full-stack ACME Corp setups tested against a real Coolify instance
- [Import Guide](docs/guides/import.md) -- adopt existing resources without rebuilding

## At a Glance

| Area | Coverage |
|---|---|
| Managed resources | 82 |
| Data sources | 96 |
| Tests | 2220+ unit and acceptance tests |
| Scenario examples | 18 ACME Corp setups |
| Adoption path | New stacks and incremental import of existing Coolify resources |

## Demo

<p align="center">
  <img src="assets/demo.gif" alt="terraform apply deploying an app via Coolify" width="100%">
</p>

A real `terraform apply` creating a project and deploying an nginx container to a Coolify server. Use the Coolify UI for visibility. Use Terraform for repeatable provisioning, reviewable changes, and disaster recovery.

## Quick Example

```hcl
terraform {
  required_providers {
    coolify = {
      source = "coolify-terraform/coolify"
    }
  }
}

provider "coolify" {
  endpoint = var.coolify_endpoint
  token    = var.coolify_token
}

resource "coolify_project" "example" {
  name = "acme-production"
}

resource "coolify_application" "api" {
  name           = "acme-api"
  project_uuid   = coolify_project.example.uuid
  server_uuid    = "your-server-uuid"
  git_repository = "https://github.com/coollabsio/coolify-examples"
  git_branch     = "v4.x"
  base_directory = "/nodejs"
  build_pack     = "nixpacks"
  ports_exposes  = "3000"
  domains        = "https://api.example.com"
}
```

For a working end-to-end setup, start with the [Quick Start](docs/guides/quickstart.md), then explore [examples/](examples/) and [examples/scenarios/](examples/scenarios/).

## Why Teams Use It

- **Reproducibility** -- rebuild your stack after a failure, without hours of clicking in the UI
- **Version control** -- review infrastructure changes in pull requests before they hit production
- **Multi-environment consistency** -- stamp out matching dev, staging, and production environments from the same configuration
- **Safer collaboration** -- share `.tf` files instead of screenshots of Coolify settings
- **Gradual adoption** -- import existing resources and move toward Terraform without a full rebuild
- **Automation** -- integrate Coolify provisioning and deployment actions into your CI/CD workflow

## Guides

- [Coolify Version Support](docs/guides/coolify-version-support.md) -- what works on Coolify 4.1, 4.2, and 4.3
- [API Coverage](API_COVERAGE.md) -- Coolify HTTP routes the provider wraps, and what to use when it does not
- [Core Concepts](docs/guides/concepts.md) -- understand the resource model
- [Choosing an Application Type](docs/guides/choosing-application-type.md) -- pick the right resource for your deployment method
- [Connecting Resources](docs/guides/connecting-resources.md) -- wire apps to databases using Coolify's Docker networking
- [Domains and HTTPS](docs/guides/domains-and-https.md) -- custom domains, automatic TLS, and URL redirects
- [Build Lifecycle](docs/guides/build-lifecycle.md) -- what happens after apply: build queuing, status, and deployment waiting
- [Secrets Management](docs/guides/secrets-management.md) -- handle passwords, tokens, and keys safely
- [Service Catalog](docs/guides/service-catalog.md) -- deploy one-click services (Plausible, Grafana, MinIO, etc.)
- [Docker Compose Stacks](docs/guides/docker-compose-services.md) -- deploy custom Docker Compose stacks with `coolify_service`
- [CI/CD Integration](docs/guides/cicd-integration.md) -- automate deployments with GitHub Actions or GitLab CI
- [Day-2 Operations](docs/guides/day-two-operations.md) -- upgrades, rollbacks, and disaster recovery
- [Common Errors](docs/guides/common-errors.md) -- error message reference with causes and fixes
- [Troubleshooting](docs/guides/troubleshooting.md) -- debugging tips and diagnostic logs
- [Migration from Community Provider](docs/guides/migration-from-community.md) -- switch from the SierraJC community provider

## Resources

| Resource | Description |
|----------|-------------|
| `coolify_project` | Manage projects (logical grouping for resources) |
| `coolify_server` | Register and configure servers |
| `coolify_server_hetzner` | Provision Hetzner Cloud servers via Coolify |
| `coolify_server_digitalocean` | Provision DigitalOcean droplets via Coolify (Coolify >= v4.2.0) |
| `coolify_server_vultr` | Provision Vultr instances via Coolify (Coolify >= v4.2.0) |
| `coolify_server_hostinger` | Purchase a Hostinger VPS via Coolify (Coolify >= v4.5.0). Destroy does not cancel the Hostinger subscription |
| `coolify_destination` | Manage Docker network destinations (Coolify >= v4.2.0) |
| `coolify_private_key` | Manage SSH keys for server access |
| `coolify_application` | Deploy apps from public Git repositories |
| `coolify_application_dockerfile` | Deploy apps from Dockerfiles |
| `coolify_application_docker_image` | Deploy apps from Docker images (Docker Hub, GHCR, etc.) |
| `coolify_application_private_git` | Deploy apps from private Git repos (SSH deploy key) |
| `coolify_application_github_app` | Deploy apps via GitHub App integration |
| `coolify_environment` | Manage project environments |
| `coolify_environment_variable` | Manage env vars for applications, services, and databases |
| `coolify_secret_manager_source` | Link an application, service, or database to a Doppler, Infisical, or Vault token (Coolify >= v4.6.0). Destroy unlinks the source and leaves the token and variables |
| `coolify_deployment` | Trigger application deployments |
| `coolify_service` | Deploy catalog services or custom Docker Compose stacks |
| `coolify_service_application` | Configure one application inside a compose service. Destroy removes Terraform state only |
| `coolify_database_postgresql` | Provision PostgreSQL databases |
| `coolify_database_mysql` | Provision MySQL databases |
| `coolify_database_mariadb` | Provision MariaDB databases |
| `coolify_database_redis` | Provision Redis instances |
| `coolify_database_mongodb` | Provision MongoDB databases |
| `coolify_database_clickhouse` | Provision ClickHouse databases |
| `coolify_database_keydb` | Provision KeyDB databases (Redis-compatible) |
| `coolify_database_dragonfly` | Provision DragonFly databases (Redis-compatible) |
| `coolify_database_sqlite` | Provision SQLite databases (Coolify 4.4 tip, not v4.4-rc.1) |
| `coolify_database_backup` | Schedule automated database backups |
| `coolify_scheduled_task` | Manage scheduled tasks on applications/services |
| `coolify_storage` | Manage persistent storage volumes |
| `coolify_directory_mount` | Bind an existing host directory into an application (Coolify >= 4.4.0, not a 4.4 release candidate) |
| `coolify_storage_backup` | Schedule backups for storage volumes (Coolify >= v4.3.0; [coollabsio/coolify#10946](https://github.com/coollabsio/coolify/pull/10946)) |
| `coolify_s3_storage` | Manage S3-compatible storage for backups (Coolify >= v4.3.0) |
| `coolify_cloud_token` | Manage cloud provider tokens (Hetzner, DigitalOcean, Vultr) |
| `coolify_github_app` | Manage GitHub App integrations |
| `coolify_gitlab_app` | Manage GitLab App sources (Coolify >= v4.3.0) |
| `coolify_tag` | Manage team tags (Coolify >= v4.2.0) |
| `coolify_resource_tag` | Attach a tag to an application, database, or service (Coolify >= v4.2.0) |
| `coolify_cloud_init_script` | Manage team cloud-init scripts (Coolify >= v4.3.0) |
| `coolify_shared_environment_variable` | Manage shared env vars at team, project, environment, or server scope (Coolify >= v4.3.0) |
| `coolify_server_proxy` | Manage server proxy settings (Coolify >= v4.3.0) |
| `coolify_server_log_drain` | Manage server log drains (Coolify >= v4.3.0) |
| `coolify_server_cloudflare_tunnel` | Manage server Cloudflare tunnel (Coolify >= v4.3.0) |
| `coolify_server_sentinel` | Manage Sentinel host metrics settings (Coolify >= v4.3.0) |
| `coolify_server_docker_cleanup` | Manage Docker cleanup schedule (Coolify >= v4.3.0) |
| `coolify_server_docker_registry` | Log a server into a Docker registry (Coolify 4.4 tip, not v4.4-rc.1) |
| `coolify_application_destination` | Attach an extra destination to an application (Coolify >= v4.2.0) |
| `coolify_notification_email` | Team email notification settings (Coolify >= v4.3.0) |
| `coolify_instance_email_settings` | Instance-wide SMTP/Resend settings (Coolify >= v4.3.10; root-team token) |
| `coolify_notification_discord` | Team Discord notification settings (Coolify >= v4.3.0) |
| `coolify_notification_telegram` | Team Telegram notification settings (Coolify >= v4.3.0) |
| `coolify_notification_slack` | Team Slack notification settings (Coolify >= v4.3.0) |
| `coolify_notification_ntfy` | Team Ntfy notification settings (Coolify >= v4.8.0) |
| `coolify_notification_gotify` | Team Gotify notification settings. Routes exist on Coolify next (preview 4.8.0-rc.1). Stable 4.7.11 returns 404 |
| `coolify_notification_pushover` | Team Pushover notification settings (Coolify >= v4.3.0) |
| `coolify_notification_webhook` | Team generic webhook notification settings (Coolify >= v4.3.0) |
| `coolify_envs_bulk` | Manage environment variables as a single atomic set |
| `coolify_application_preview` | Track a Coolify PR preview (does not create it); optional domain PATCH on Coolify >= v4.3.15 |
| `coolify_api_settings` | Manage Coolify API and MCP server settings |
| `coolify_backup_execution` | Trigger database backup executions |
| `coolify_cloud_token_validate` | Validate cloud provider tokens |
| `coolify_resource_action` | Trigger start/stop/restart actions on resources |
| `coolify_s3_storage_validate` | Validate S3 storage connectivity |
| `coolify_server_validate` | Validate server SSH connectivity |

## Data Sources

| Data Source | Description |
|-------------|-------------|
| `coolify_project` / `coolify_projects` | Read project(s) |
| `coolify_server` / `coolify_servers` | Read server(s) |
| `coolify_server_resources` / `coolify_server_domains` | List resources and domains on a server |
| `coolify_server_validation` | Validate server connectivity |
| `coolify_private_key` / `coolify_private_keys` | Read SSH key(s) |
| `coolify_application` / `coolify_applications` | Read application(s) |
| `coolify_application_logs` | Read application logs |
| `coolify_database` / `coolify_databases` | Read database(s) |
| `coolify_environment` / `coolify_environments` | Read environment(s) |
| `coolify_environment_variable` / `coolify_environment_variables` | Read / list env vars for an application, service, or database |
| `coolify_secret_manager_source` | Read the secret manager link for an application, service, or database (Coolify >= v4.6.0) |
| `coolify_deployment` / `coolify_deployments` | Read / list deployments for an application |
| `coolify_service` / `coolify_services` | Read service(s) |
| `coolify_scheduled_task` / `coolify_scheduled_tasks` / `coolify_task_executions` | Read scheduled task(s) and executions |
| `coolify_storage` / `coolify_storages` | Read / list persistent storage volumes |
| `coolify_s3_storage` / `coolify_s3_storages` | Read / list S3-compatible storage configurations (Coolify >= v4.3.0) |
| `coolify_cloud_token` / `coolify_cloud_tokens` | Read cloud token(s) |
| `coolify_github_app` / `coolify_github_apps` / `coolify_github_app_repositories` / `coolify_github_app_branches` | Read GitHub App(s), repos, branches |
| `coolify_gitlab_app` / `coolify_gitlab_apps` | Read GitLab App(s) (Coolify >= v4.3.0) |
| `coolify_gitea_apps` | List Gitea sources for the team (Coolify >= v4.7.0). Secrets are not read |
| `coolify_vulnerabilities` / `coolify_resource_vulnerabilities` | Read image-scan status for the team, or findings for one application, service, or database (Coolify >= v4.7.0) |
| `coolify_tag` / `coolify_tags` | Read team tag(s) (Coolify >= v4.2.0) |
| `coolify_cloud_init_script` / `coolify_cloud_init_scripts` | Read / list cloud-init scripts (Coolify >= v4.3.0) |
| `coolify_backup_executions` | List backup execution history |
| `coolify_resources` | List all resources on a server |
| `coolify_team` / `coolify_teams` / `coolify_team_members` | Read team(s) and members |
| `coolify_health` | Read Coolify instance health status |
| `coolify_notification_discord` / `coolify_notification_slack` / `coolify_notification_email` / `coolify_notification_telegram` / `coolify_notification_webhook` / `coolify_notification_pushover` / `coolify_notification_ntfy` / `coolify_notification_gotify` | Read team notification channel settings (Discord through Pushover require Coolify >= v4.3.0; Ntfy requires >= v4.8.0; Gotify is preview / next, and stable 4.7.11 returns 404) |
| `coolify_storage_backup_executions` | One page of volume backup runs. The provider calls the route on every reported version. An unmatched 404 means this build does not serve the list |
| `coolify_instance_email_settings` | Read instance-wide SMTP/Resend settings (Coolify >= v4.3.10; root-team token) |
| `coolify_version` | Read the Coolify instance version |
| `coolify_hetzner_images` / `coolify_hetzner_locations` / `coolify_hetzner_server_types` / `coolify_hetzner_ssh_keys` / `coolify_hetzner_firewalls` / `coolify_hetzner_networks` | Read Hetzner cloud resources (firewalls and networks require Coolify >= v4.2.0) |
| `coolify_digitalocean_regions` / `coolify_digitalocean_sizes` / `coolify_digitalocean_images` / `coolify_digitalocean_ssh_keys` | Read DigitalOcean cloud resources (Coolify >= v4.2.0) |
| `coolify_vultr_regions` / `coolify_vultr_plans` / `coolify_vultr_os` / `coolify_vultr_ssh_keys` | Read Vultr cloud resources (Coolify >= v4.2.0) |
| `coolify_destination` / `coolify_destinations` | Read Docker network destination(s) (Coolify >= v4.2.0) |

## What You Can Do

Deploy a full stack (app, database, backups, env vars) in a single `terraform apply`, or adopt the provider incrementally by importing your existing Coolify resources.

**Real-world scenarios included** -- 18 tested ACME Corp examples cover common patterns:

| Scenario | What it deploys |
|---|---|
| [acme-website](examples/scenarios/acme-website) | Project + PostgreSQL + web app + env vars |
| [acme-api](examples/scenarios/acme-api) | Dockerfile + Docker image apps + Redis + scheduled tasks + backups |
| [acme-backups](examples/scenarios/acme-backups) | Backup scheduling, S3 off-site storage, execution monitoring |
| [acme-notifications](examples/scenarios/acme-notifications) | Team Discord/email/webhook channels (Coolify >= 4.3) |
| [acme-multi-env](examples/scenarios/acme-multi-env) | Terraform modules for dev/staging environments |
| [acme-databases](examples/scenarios/acme-databases) | All 8 database engines side by side |
| [acme-platform](examples/scenarios/acme-platform) | Private keys, environments, storage, data sources |
| [acme-docker](examples/scenarios/acme-docker) | Docker image tag handling, scheduled tasks, storage |
| [acme-integrations](examples/scenarios/acme-integrations) | Managed services from the Coolify catalog |
| [acme-private-repo](examples/scenarios/acme-private-repo) | SSH deploy key + private Git repo + deployment with wait |
| [acme-team-ops](examples/scenarios/acme-team-ops) | Team management, server discovery, project inventory |
| [acme-day2-ops](examples/scenarios/acme-day2-ops) | Stop/start/restart resources with trigger-based re-execution |
| [acme-preview-deploy](examples/scenarios/acme-preview-deploy) | Dockerfile app + track PR 1/2 (Coolify creates the preview) |
| [acme-github-cicd](examples/scenarios/acme-github-cicd) | GitHub App CI/CD pipeline with env vars + deployment |
| [acme-compose-git](examples/scenarios/acme-compose-git) | Custom Docker Compose stack via docker_compose_raw |
| [acme-env-scale](examples/scenarios/acme-env-scale) | Bulk env var management with shared + per-app patterns |
| [acme-hetzner-infra](examples/scenarios/acme-hetzner-infra) | Hetzner Cloud server provisioning + build server |
| [acme-import-existing](examples/scenarios/acme-import-existing) | Import pre-existing Coolify resources into Terraform state |

Every scenario has `terraform test` integration tests that run against a real Coolify instance.

## Features

- **Import existing resources** -- bring your current Coolify setup under Terraform management without rebuilding ([guide](docs/guides/import.md))
- **Configurable timeouts** -- handle slow builds gracefully (`timeouts = { create = "30m" }`)
- **Input validation** -- catch mistakes at plan time (invalid UUIDs, bad cron expressions, out-of-range ports)
- **Connection health check** -- the provider validates your API connection before making any changes
- **Reliable API calls** -- automatic retry with exponential backoff on transient failures (429, 5xx, network errors)
- **FIPS 140-3 cryptography** -- release binaries include the Go native FIPS module (CMVP #5247), enabled by default ([details](docs/guides/installation.md#fips-140-3-cryptography))

## Requirements

- [Terraform](https://www.terraform.io/downloads.html) >= 1.6 or [OpenTofu](https://opentofu.org/) >= 1.6
- [Go](https://golang.org/doc/install) >= 1.26 (for building from source)
- A running [Coolify](https://coolify.io/) instance (v4.x)

The provider is built on the [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework), which implements the standard gRPC plugin protocol. All `terraform` commands in this documentation work identically with `tofu`.

## Extended Example

The quick example above shows the minimal provider shape. This example adds a database and shows how a fuller stack links resources together.

```hcl
terraform {
  required_providers {
    coolify = {
      source = "coolify-terraform/coolify"
    }
  }
}

provider "coolify" {
  endpoint = "https://your-coolify-instance"
  token    = "your-api-token"
}

resource "coolify_project" "example" {
  name        = "my-project"
  description = "Managed by Terraform"
}

resource "coolify_database_postgresql" "db" {
  name          = "my-database"
  project_uuid  = coolify_project.example.uuid
  server_uuid   = "your-server-uuid"
  image         = "postgres:16"
  postgres_user = "app"
  postgres_db   = "myapp"
  # postgres_password omitted here. The provider stores the generated
  # sensitive value in Terraform state after create.
}

resource "coolify_application" "web" {
  name           = "my-web-app"
  project_uuid   = coolify_project.example.uuid
  server_uuid    = "your-server-uuid"
  git_repository = "https://github.com/coollabsio/coolify-examples"
  git_branch     = "v4.x"
  base_directory = "/nodejs"
  build_pack     = "nixpacks"
  ports_exposes  = "3000"
  domains = "https://app.example.com"
}
```

See the [examples/](examples/) directory for per-resource examples (including
sensitive variable handling for
[`coolify_database_postgresql`](examples/resources/coolify_database_postgresql/resource.tf)
and [`coolify_github_app`](examples/resources/coolify_github_app/resource.tf)),
and the [ACME Corp scenarios](#what-you-can-do) above for full-stack examples.

## Authentication

The provider requires a Coolify API token. Coolify's API is disabled by default, so first enable it in the Coolify UI under **Settings**. Then generate a token under **Security > API Tokens**. Otherwise provider operations fail with `Unauthenticated`.

| Attribute | Environment Variable | Description |
|-----------|---------------------|-------------|
| `endpoint` | `COOLIFY_ENDPOINT` | Coolify API base URL |
| `token` | `COOLIFY_TOKEN` | API bearer token |

## Development

Install the local prerequisites, then bootstrap the repo-managed tools before
running the commands below:

- Go 1.26
- GNU Make (Git Bash or WSL on Windows)
- Terraform >= 1.6
- Python 3.9+

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full prerequisite list and local setup.

```bash
make tools         # Install CI-pinned local tools into ./bin
make acc-bootstrap # After local Coolify containers are running, prepare token/server/S3 fixtures
make acc-preflight # Verify required env, API reachability, and optional acceptance fixtures
```

`make tools` installs the pinned local versions of `golangci-lint`,
`goreleaser`, `actionlint`, and `tfplugindocs` used by the repo workflows. `make acc-bootstrap`
wraps the supported [`scripts/setup-coolify-test.sh`](scripts/setup-coolify-test.sh)
helper and prints the `COOLIFY_*` exports to copy into your shell once the
local Coolify instance is up. `make acc-preflight` checks the required
acceptance environment, confirms the API is reachable, validates any
user-supplied `COOLIFY_SERVER_UUID` against `/api/v1/servers`, and warns when
optional fixtures are still missing. See [CONTRIBUTING.md](CONTRIBUTING.md)
for full local setup details, and run `make help` to list the supported local
targets from [GNUmakefile](GNUmakefile).

```bash
make build                                      # Compile the provider
make test                                       # Run unit tests only (race detector enabled)
make test-pkg PKG=./internal/service/project/   # Run one package with repo-standard unit-test flags
make testacc-pkg PKG=./internal/service/project/ # Run one package with serialized repo-standard acceptance-test flags
make testacc                                    # Run acceptance tests with serialized package and in-package execution
make lint                                       # Run golangci-lint
make fmt                                        # Format code (gofmt + go mod tidy)
make docs                                       # Regenerate documentation via tfplugindocs
make validate                                   # Check HCL formatting in examples/
make python-test                                # Run Python unit tests for scripts/
make install                                    # Install provider to local Go bin
make ci                                         # Run the aggregate local checks (includes python-test; acceptance tests run separately)
```

`make ci` does not run acceptance tests. If your change touches real Coolify
API behavior, run `make acc-preflight` first, then `make testacc` or
`make testacc-pkg PKG=...`.

Required acceptance env vars are `COOLIFY_ENDPOINT` and `COOLIFY_TOKEN`.
`COOLIFY_SERVER_UUID` is an optional override, but `make acc-preflight`
expects it to be returned by `/api/v1/servers`. Otherwise the acceptance
helpers use the first visible server returned by the API. Optional fixture
gates are: `COOLIFY_HETZNER_TOKEN` for cloud token and Hetzner packages,
`COOLIFY_S3_STORAGE_UUID` for S3 backup coverage, and `COOLIFY_GITHUB_APP_*`
for the GitHub App application acceptance test.

Application acceptance tests also need a validated visible server with SSH
access. For local provider testing with `dev_overrides`, acceptance test setup,
and project structure details, see [CONTRIBUTING.md](CONTRIBUTING.md) and
[TESTING.md](TESTING.md).

### CI Pipeline

11 jobs in the CI workflow: Detect Changes, DCO (PR only), Test, Coverage
(merge shards), Lint,
Validate (includes examples, docs, Trivy, Gitleaks), Workflow Lint
(actionlint + zizmor), Scenario Tests
(core, github-cicd, and hetzner suites),
Acceptance Tests, Contract Freshness (weekly), and a CI gate job.

## Troubleshooting

Enable provider debug logging to diagnose issues:

```bash
# Debug level: CRUD operations and state changes
TF_LOG_PROVIDER=DEBUG terraform plan

# Trace level: full HTTP request/response logging
TF_LOG_PROVIDER=TRACE terraform plan
```

Sensitive fields in structured JSON payloads, including passwords, tokens,
private keys, and environment variable values, are automatically redacted in
log output. Non-JSON bodies are omitted. See the
[Troubleshooting Guide](https://registry.terraform.io/providers/coolify-terraform/coolify/latest/docs/guides/troubleshooting)
for details.

## License

MPL-2.0
# Testing Guide

This provider has two kinds of tests: **unit tests** (against mock HTTP
servers) and **acceptance tests** (against a real Coolify instance).

## Unit Tests

Unit tests use `httptest.NewServer` to simulate the Coolify API. They
validate code logic (schema mapping, state handling, error paths) without
requiring any external infrastructure.

```bash
make test
```

All unit tests run with `-race` detection and must pass in CI.

`make test` runs pure packages (client, flex, filter, validate, spectest,
acctest) with higher in-package parallelism, then plugin packages
(`internal/provider`, `internal/service/...`) with `-parallel=1`. Plugin
packages fork the Terraform binary under `resource.UnitTest`; higher
in-package parallelism under `-race` has caused TSAN segfaults.

CI shards unit tests across 4 runners (`scripts/ci-unit-packages.sh`) so
the heaviest packages (application, service, redis) do not serialize the
critical path.

### Writing a unit test

1. Create `resource_test.go` in the resource's package
2. Build a mock HTTP server handling the CRUD endpoints
3. Wrap with `acctest.WithVersionEndpoint()` (provider health check)
4. Use `resource.UnitTest()` and `acctest.TestProtoV6ProviderFactories()`
5. Use `acctest.TestResourceConfig()` for HCL config generation

Every resource test should include these scenarios:
- **Create** with attribute verification
- **Idempotency** (`PlanOnly: true, ExpectNonEmptyPlan: false`)
- **Update** (change attributes, verify plan applied)
- **Import** (import by ID, verify state matches)
- **Disappears** (simulate out-of-band deletion)
- **CheckDestroy** (verify cleanup after `terraform destroy`)

## Scenario Tests

`terraform test` under `examples/scenarios/` boots a real Coolify
instance in CI. `scripts/run-scenario-tests.sh` retries
`acme-github-cicd` once when Coolify reports deploy status `failed`
(see #728). A single failed Coolify build is not a provider regression
if Acceptance Tests on the same SHA are green; inspect the job artifact
(`scenario-diag/` plus compose logs) and the `coolify_deployment`
error, which now includes the last Coolify deployment log lines.

CI runs three Scenario Tests suites in parallel (each boots its own
Coolify only when that suite will actually run):

| Suite | Dirs | Why it is separate |
|-------|------|--------------------|
| `core` | 16 `acme-*` except the two below | API and config applies; a few minutes after setup |
| `github-cicd` | `acme-github-cicd` | Real deploy with `wait_for_completion` (up to 15m). Skips Coolify boot if GitHub App secrets are empty |
| `hetzner` | `acme-hetzner-infra` | Two real Hetzner CX22 servers. Skips Coolify boot if Hetzner token is empty |

Do not even-split the 18 dirs across many runners. Each extra suite is
another Coolify image pull next to the two Acceptance Test boots.
Setup still fails at 180s for `compose up`, 180s for register, and
300s for the bootstrap script. Local default is `SCENARIO_SUITE=all`
(every dir, one process):

```bash
bash scripts/run-scenario-tests.sh --suite core
bash scripts/run-scenario-tests.sh --list --suite all
```

CI uses `scripts/ci-scenario-suite-need.sh` to skip Coolify boot when the
suite secret is empty. It accepts `GITHUB_APP_ID` /
`COOLIFY_GITHUB_APP_APP_ID` / `TF_VAR_github_app_id` and `HETZNER_TOKEN` /
`COOLIFY_HETZNER_TOKEN` / `TF_VAR_hetzner_api_token`.

## Acceptance Tests

Acceptance tests run against a real Coolify instance. They exercise the
full Terraform lifecycle: `plan` -> `apply` -> `read` -> `update` ->
`import` -> `destroy`.

### Prerequisites

You need:

- a local Coolify instance running on `http://localhost:8000`
- Docker plus the official multi-service Coolify installation below
- a validated visible server with SSH access for application-style tests
- passwordless sudo for the current user if you want to use `make acc-bootstrap`
- Python 3.9+ with `venv` support the first time `make acc-bootstrap` installs Playwright

Use the official multi-service installation to set up a local Coolify instance:

```bash
# 1. Create directories (no sudo needed under $HOME)
COOLIFY_DATA_DIR="$HOME/coolify-data"
mkdir -p "$COOLIFY_DATA_DIR"/{source,ssh/{keys,mux},applications,databases,backups,services,proxy,webhooks-during-maintenance}
mkdir -p "$COOLIFY_DATA_DIR/proxy/dynamic"

# 2. Download official compose files
cd "$COOLIFY_DATA_DIR/source"
curl -fsSL https://cdn.coollabs.io/coolify/docker-compose.yml -o docker-compose.yml
curl -fsSL https://cdn.coollabs.io/coolify/docker-compose.prod.yml -o docker-compose.prod.yml
curl -fsSL https://cdn.coollabs.io/coolify/.env.production -o .env

# 3. Rewrite volume mounts to use $HOME instead of /data/coolify
sed -i "s|/data/coolify|$COOLIFY_DATA_DIR|g" docker-compose.yml docker-compose.prod.yml .env

# 4. Generate secrets
sed -i "s|APP_ID=.*|APP_ID=$(openssl rand -hex 16)|g" .env
sed -i "s|APP_KEY=.*|APP_KEY=base64:$(openssl rand -base64 32)|g" .env
sed -i "s|DB_PASSWORD=.*|DB_PASSWORD=$(openssl rand -base64 32 | tr -d '/+=')|g" .env
sed -i "s|REDIS_PASSWORD=.*|REDIS_PASSWORD=$(openssl rand -base64 32 | tr -d '/+=')|g" .env
sed -i "s|PUSHER_APP_ID=.*|PUSHER_APP_ID=$(openssl rand -hex 32)|g" .env
sed -i "s|PUSHER_APP_KEY=.*|PUSHER_APP_KEY=$(openssl rand -hex 32)|g" .env
sed -i "s|PUSHER_APP_SECRET=.*|PUSHER_APP_SECRET=$(openssl rand -hex 32)|g" .env

# 5. Generate SSH keys for localhost server
ssh-keygen -t ed25519 -f "$COOLIFY_DATA_DIR/ssh/keys/id.root@host.docker.internal" -N "" -q
mkdir -p ~/.ssh
cat "$COOLIFY_DATA_DIR/ssh/keys/id.root@host.docker.internal.pub" >> ~/.ssh/authorized_keys
chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys
# Archive publish writes this mount as uid 9999. install.sh uses 9999:root mode 700.
sudo chown 9999:root "$COOLIFY_DATA_DIR/applications"
sudo chmod 700 "$COOLIFY_DATA_DIR/applications"

# 6. Create Docker network and start
docker network create --attachable coolify
cd "$COOLIFY_DATA_DIR/source"
docker compose --env-file .env -f docker-compose.yml -f docker-compose.prod.yml \
  up -d --pull always --remove-orphans --force-recreate
```

Wait 30-60 seconds for Coolify to start, then complete registration at
http://localhost:8000/register.

**Important**: The API is disabled by default on fresh installs. Enable it
via the Settings page in the UI, or directly in the database:

```bash
docker exec coolify-db psql -U coolify -d coolify \
  -c "UPDATE instance_settings SET is_api_enabled = true;"
```

#### Repo-supported bootstrap and preflight

After the local Coolify containers are up, use the repo helper to finish the
acceptance fixture setup:

```bash
make acc-bootstrap
# Copy the printed COOLIFY_* exports into your shell, then:
make acc-preflight
```

`make acc-bootstrap` wraps [`scripts/setup-coolify-test.sh`](scripts/setup-coolify-test.sh).
It registers the first admin user if needed, enables the API, creates a local
API token, validates the default localhost server, and creates the local MinIO
S3 fixture used by backup acceptance coverage. `make acc-preflight` requires
`COOLIFY_ENDPOINT` and `COOLIFY_TOKEN`, checks API reachability, fails if
`COOLIFY_SERVER_UUID` is set but not returned by `/api/v1/servers`, warns when
no visible server is available without an override, and reports which optional
fixtures are still missing.

| Variable | Required | Purpose |
|----------|----------|---------|
| `COOLIFY_ENDPOINT` | Yes | Coolify API base URL |
| `COOLIFY_TOKEN` | Yes | API bearer token |
| `COOLIFY_SERVER_UUID` | No | Override server auto-discovery for acceptance helpers. `make acc-preflight` verifies that the UUID is visible to the current API token. |
| `COOLIFY_HETZNER_TOKEN` | No | Required only for `cloudtoken` and Hetzner-related acceptance packages |
| `COOLIFY_S3_STORAGE_UUID` | No | Required for S3 backup coverage (`coolify_database_backup` and `coolify_storage_backup` S3 paths) if you are not using `make acc-bootstrap` |
| `COOLIFY_GITHUB_APP_*` | No | Required for the GitHub App application acceptance test |

`coolify_storage_backup` acceptance (`TestAccStorageBackupResource_CRUD` and `_S3`) needs a Coolify image with `VolumeBackupsController` (coollabsio/coolify#10946; not in tag `v4.2.0`). CI sets `LATEST_IMAGE=preview` in [`.github/actions/setup-coolify`](.github/actions/setup-coolify/action.yml). Docker Hub no longer publishes `edge`. Locally, add `LATEST_IMAGE=preview` to the Coolify compose `.env` before `docker compose up`. `make acc-preflight` warns when the volume-backup routes are missing; the tests also probe and skip with a clear reason. No extra secrets for the local schedule path; the S3 path needs `COOLIFY_S3_STORAGE_UUID` (same MinIO fixture as database backup S3 tests).

**Pinning the Coolify image (when `:preview` is flaky):** compose uses `${LATEST_IMAGE:-latest}`. Prefer a known-good multi-arch SHA tag from Coolify's `coolify-sha-build` workflow (tags look like `sha-<full-git-sha>` on Docker Hub / GHCR):

```bash
# Local compose .env
LATEST_IMAGE=sha-2180a5e7effdf8a994eaeb871d0ac77fa0be8fea

# CI setup-coolify composite action
# uses: ./.github/actions/setup-coolify
# with:
#   coolify-image-tag: sha-2180a5e7effdf8a994eaeb871d0ac77fa0be8fea
```

Confirm the SHA includes #10946+ (or that `VolumeBackupsController.php` is in the image). `preview` tracks tip and can move day-to-day.

#### Server validation for application tests

Application-related tests require a validated server with SSH access.
Without this, application creation can fail with `Application created but
refresh failed` when the provider cannot read the app back. See the
[coolify-test-instance skill](../../.grok/skills/coolify-test-instance/SKILL.md)
for the full SSH and server setup procedure.

### Running acceptance tests

Start with the repo-supported preflight and Make targets:

```bash
make acc-preflight
make testacc
make testacc-pkg PKG=./internal/service/application/
make testacc-pkg PKG=./internal/service/project/ RUN=TestAccProjectResource_CRUD
```

Cloud token and Hetzner-related acceptance tests require a real
`COOLIFY_HETZNER_TOKEN`. Those tests call Coolify endpoints that validate the
provided token against Hetzner, so placeholder values will be rejected. The
main affected packages today are `internal/service/cloudtoken` and
`internal/service/hetzner`.

GitHub App application acceptance requires live `COOLIFY_GITHUB_APP_*`
fixture variables because Coolify verifies repository access during
`POST /applications/private-github-app`. The main affected test today is
`internal/service/application.TestAccGitHubAppApplicationResource_CRUD`.
Coolify 4.1.2 can return HTTP 500 on that POST when GitHub token mint
throws (clock skew, GitHub 5xx) before the application is saved. The
client retries that create on 500.

**Important**: Running acceptance tests in parallel can overwhelm the
Coolify API and cause false timeout failures. Serialize both packages and
in-package tests. `-parallel=1` only serializes tests inside one package;
`go test` still runs several packages at once unless you also pass `-p 1`.
The Make targets above already do both for full-suite and package-scoped
runs. Nightly acceptance on Coolify `latest` passes `-p 1` for the same
reason (`scripts/ci-acc-go-args.sh`). These are the lower-level `go test`
equivalents:

```bash
# Run all acceptance tests (sequential packages and in-package tests, avoids API overload and TSAN/fork crashes)
TF_ACC=1 go test -race -v -cover -count=1 -timeout=120m -p 1 -parallel=1 -run 'TestAcc' ./...

# Run a specific test
TF_ACC=1 go test -race -v -cover -count=1 -parallel=1 -timeout=30m \
  -run TestAccProjectResource_CRUD ./internal/service/project/

# Run all acceptance tests for a package
TF_ACC=1 go test -race -v -cover -count=1 -parallel=1 -timeout=30m \
  -run TestAcc ./internal/service/application/
```

### Writing an acceptance test

#### File naming

Acceptance tests go in separate files from unit tests:
- Resources: `resource_acc_test.go`
- Data sources: `data_source_acc_test.go`

#### Test function pattern

```go
func TestAccMyResource_CRUD(t *testing.T) {
    t.Parallel()
    acctest.AccTestSkipIfNoTFAcc(t)  // skip if TF_ACC not set
    acctest.TestAccPreCheck(t)        // verify ENDPOINT + TOKEN
    name := acctest.RandomWithPrefix("tf-acc-myres")

    resource.Test(t, resource.TestCase{
        ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
        Steps: []resource.TestStep{
            // Create
            {
                Config: myResourceConfig(name, ""),
                Check:  resource.TestCheckResourceAttrSet("coolify_my_resource.test", "uuid"),
            },
            // Update
            {
                Config: myResourceConfig(name, `description = "updated"`),
                Check:  resource.TestCheckResourceAttr("coolify_my_resource.test", "description", "updated"),
            },
            // Import
            {
                ResourceName:                         "coolify_my_resource.test",
                ImportState:                          true,
                ImportStateVerify:                    true,
                ImportStateVerifyIdentifierAttribute: "uuid",
            },
        },
    })
}
```

#### Key differences from unit tests

| Aspect | Unit Test | Acceptance Test |
|--------|-----------|-----------------|
| Function prefix | `TestMyResource_Create` | `TestAccMyResource_CRUD` |
| Test function | `resource.UnitTest()` | `resource.Test()` |
| Provider config | `acctest.ProviderBlockForURL(srv.URL)` | `acctest.ConfigProviderBlock()` |
| HTTP server | `httptest.NewServer(...)` | Real Coolify instance |
| Server UUID | Hardcoded in mock | `acctest.AccTestServerUUID(t)` |
| Guard | None | `AccTestSkipIfNoTFAcc` + `TestAccPreCheck` |

#### Resources that need a server

Many resources (applications, databases, services) require a server UUID.
Use `acctest.AccTestServerUUID(t)` which:
1. Checks `COOLIFY_SERVER_UUID` env var first
2. Falls back to querying the API for the first available server
3. Skips the test if no server is available

#### Dependency chains

Dependent resources should be created in a single Terraform config using
resource references (not hardcoded UUIDs):

```go
func myAppConfig(name, serverUUID string) string {
    return acctest.ConfigProviderBlock() + fmt.Sprintf(`
resource "coolify_project" "test" {
  name = %[1]q
}
resource "coolify_application_dockerfile" "test" {
  project_uuid        = coolify_project.test.uuid
  server_uuid         = %[2]q
  dockerfile_location = base64encode(<<-DOCKERFILE
    FROM nginx:alpine
    EXPOSE 80
  DOCKERFILE
  )
  ports_exposes       = "80"
}
`, name, serverUUID)
}
```

Terraform handles creation order and cleanup automatically.

#### Composite import IDs

Resources with composite import IDs (e.g., `project_uuid:name`) need
`ImportStateIdFunc`:

```go
{
    ResourceName:  "coolify_environment.test",
    ImportState:   true,
    ImportStateIdFunc: func(s *terraform.State) (string, error) {
        rs := s.RootModule().Resources["coolify_environment.test"]
        return rs.Primary.Attributes["project_uuid"] + ":" +
               rs.Primary.Attributes["name"], nil
    },
}
```

#### Sensitive fields on import

Fields the API does not return (passwords, keys, secrets) must be
excluded from import verification:

```go
ImportStateVerifyIgnore: []string{"private_key", "postgres_password"},
```

### Available test helpers

| Helper | Purpose |
|--------|---------|
| `acctest.AccTestSkipIfNoTFAcc(t)` | Skip if `TF_ACC` not set |
| `acctest.TestAccPreCheck(t)` | Verify `COOLIFY_ENDPOINT` + `COOLIFY_TOKEN` |
| `acctest.AccTestClient(t)` | Return a configured API client |
| `acctest.AccTestServerUUID(t)` | Discover a usable server UUID |
| `acctest.ConfigProviderBlock()` | Provider HCL from env vars |
| `acctest.TestProtoV6ProviderFactories()` | Provider factory for tests |
| `acctest.RandomWithPrefix(prefix)` | Generate unique resource names |

## Acceptance Test Coverage

### Resources (82 total)

| Resource | Acc Test | Create | Update | Import | Notes |
|----------|----------|--------|--------|--------|-------|
| `coolify_project` | Yes | Yes | Yes | Yes | |
| `coolify_private_key` | Yes | Yes | Yes | Yes | |
| `coolify_environment` | Yes | Yes | Yes | Yes | Name and description PATCHed in place |
| `coolify_application_dockerfile` | Yes | Yes | Yes | Yes | |
| `coolify_database_postgresql` | Yes | Yes | Yes | Yes | |
| `coolify_service` | Yes | Yes | N/A | Yes | All fields RequiresReplace |
| `coolify_service_application` | Yes | Yes | Yes | Yes | Adopts an application the service already created. Destroy does not delete the container |
| `coolify_deployment` | Yes | Yes | N/A | Yes | Trigger resource, no update |
| `coolify_environment_variable` | Yes | Yes | Yes | Yes | |
| `coolify_database_backup` | Yes | Yes | Yes | Yes | |
| `coolify_application_docker_image` | Yes | Yes | Yes | Yes | Uses nginx:alpine |
| `coolify_cloud_token` | Yes | Yes | Yes | Yes | |
| `coolify_scheduled_task` | Yes | Yes | Yes | Yes | Attached to dockerfile app |
| `coolify_secret_manager_source` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.6.0. Linking needs an integration token, and creating that token calls the remote secret manager, so acceptance is not run here |
| `coolify_storage` | Yes | Yes | Yes | Yes | Attached to dockerfile app |
| `coolify_directory_mount` | Yes | Yes | Yes | Yes | Application host directory bind. Requires Coolify >= 4.4.0, not a 4.4 release candidate. Skips when `SupportsApplicationDirectoryMount` is false |
| `coolify_s3_storage` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_database_mysql` | Yes | Yes | Yes | Yes | Second DB type for coverage |
| `coolify_application` | Yes | Yes | Yes | Yes | Public git with coollabsio/coolify-examples |
| `coolify_application_private_git` | Yes | Yes | Yes | Yes | SSH URL, dummy key |
| `coolify_application_github_app` | Yes | Yes | Yes | Yes | Requires live `COOLIFY_GITHUB_APP_*` fixture env vars with repository access |
| `coolify_application_gitea_app` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.7.0. Skips unless `COOLIFY_GITEA_APP_UUID` and `COOLIFY_GITEA_REPOSITORY` are set |
| `coolify_github_app` | Yes | Yes | N/A | Yes | Uses a Terraform-managed private key fixture; create/update work without repository access |
| `coolify_notification_discord` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_notification_email` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_instance_email_settings` | Yes | Yes | Yes | Yes | Instance singleton; requires Coolify >= v4.3.10 and a root-team token |
| `coolify_notification_telegram` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_notification_slack` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_notification_ntfy` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.8.0 |
| `coolify_notification_gotify` | Yes | Yes | Yes | Yes | Team singleton. Skips below 4.8.0 and when GET /notifications/gotify is an unmatched 404 |
| `coolify_notification_pushover` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_notification_webhook` | Yes | Yes | Yes | Yes | Team singleton; requires Coolify >= v4.3.0 |
| `coolify_server` | Yes | Yes | Yes | Yes | RFC 5737 IP (192.0.2.1), not reachable |
| `coolify_server_hetzner` | Yes | Yes | Yes | Yes | Needs `COOLIFY_HETZNER_TOKEN` |
| `coolify_server_hostinger` | Yes | Yes | Yes | Yes | Needs `COOLIFY_HOSTINGER_TOKEN` and `COOLIFY_HOSTINGER_ACC_PURCHASE`. The test buys a real VPS. Destroy deletes the Coolify server only; the subscription keeps billing in hPanel |
| `coolify_database_clickhouse` | Yes | Yes | Yes | Yes | |
| `coolify_database_mariadb` | Yes | Yes | Yes | Yes | |
| `coolify_database_mongodb` | Yes | Yes | Yes | Yes | |
| `coolify_database_redis` | Yes | Yes | Yes | Yes | |
| `coolify_database_dragonfly` | Yes | Yes | Yes | Yes | |
| `coolify_database_keydb` | Yes | Yes | Yes | Yes | |
| `coolify_database_sqlite` | Yes | Yes | Yes | Yes | Coolify 4.4 tip only; skips when POST /databases/sqlite is absent |
| `coolify_application_preview` | Yes | Yes | N/A | N/A | Preview deployment lifecycle |
| `coolify_api_settings` | Yes | Yes | Yes | N/A | Enable/disable API and MCP settings |
| `coolify_backup_execution` | Yes | Yes | N/A | N/A | Trigger resource |
| `coolify_cloud_token_validate` | Yes | Yes | N/A | N/A | Trigger resource, needs `COOLIFY_HETZNER_TOKEN` |
| `coolify_resource_action` | Yes | Yes | N/A | N/A | Start/stop/restart trigger with force-replace |
| `coolify_s3_storage_validate` | Yes | Yes | N/A | N/A | Trigger resource; creates disposable S3 storage (does not use bootstrap minio-test UUID) |
| `coolify_server_validate` | Yes | Yes | N/A | N/A | Trigger resource |
| `coolify_envs_bulk` | Yes | Yes | N/A | N/A | Atomic env var set management |
| `coolify_gitlab_app` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_integration_token` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.6.0. Create checks the secret with Cloudflare, Doppler, Infisical, or Vault, so acceptance is not run here |
| `coolify_tag` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.2.0 |
| `coolify_resource_tag` | Unit | Yes | N/A | Yes | Requires Coolify >= v4.2.0 |
| `coolify_cloud_init_script` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_shared_environment_variable` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_server_proxy` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0; destroy leaves remote config |
| `coolify_server_log_drain` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0; destroy disables drains |
| `coolify_server_cloudflare_tunnel` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_server_sentinel` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0 |
| `coolify_server_image_scanning` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.7.0. Skips on older instances. Import ignores scanner progress fields |
| `coolify_team_settings` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.7.0. Team singleton; import id `current`. Skips on older instances |
| `coolify_server_docker_cleanup` | Unit | Yes | Yes | Yes | Requires Coolify >= v4.3.0; destroy leaves schedule |
| `coolify_server_docker_registry` | Yes | Yes | Yes | Yes | Coolify 4.4 tip only. Skips when the registry route is absent. Login steps also skip unless `COOLIFY_DOCKER_REGISTRY_USERNAME` and `COOLIFY_DOCKER_REGISTRY_PASSWORD` are set, because Coolify runs `docker login` on the server |
| `coolify_application_destination` | Unit | Yes | N/A | Yes | Extra destination only; requires Coolify >= v4.2.0 |
| `coolify_application_archive` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0. Destroy deletes the application |
| `coolify_application_archive_deploy` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0. Destroy does not delete the application |
| `coolify_application_destination_deploy` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0 |
| `coolify_application_exec` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0. A stopped application returns no running container |
| `coolify_application_preview_approval` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0 |
| `coolify_server_exec` | Yes | Yes | N/A | N/A | Requires Coolify >= v4.8.0. Skips when the terminal is disabled |
| `coolify_database_influxdb` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.8.0 |
| `coolify_project_config_link` | Yes | Yes | Yes | Yes | Requires Coolify >= v4.8.0 |
| `coolify_project_config_plan` | Unit | Yes | N/A | N/A | Requires Coolify >= v4.8.0 |
| `coolify_project_config_template_plan` | Unit | Yes | N/A | N/A | Requires Coolify >= v4.8.0. Needs a git source |
| `coolify_project_config_template` | Unit | Yes | N/A | N/A | Requires Coolify >= v4.8.0. Needs a git source |
| `coolify_project_config_apply` | Unit | Yes | N/A | N/A | Requires Coolify >= v4.8.0 |
| `coolify_project_config_revision_action` | Unit | Yes | N/A | N/A | Requires Coolify >= v4.8.0 |

### Data Sources (96 total)

| Data Source | Acc Test | Notes |
|-------------|----------|-------|
| `coolify_notification_discord` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_notification_slack` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_notification_email` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_instance_email_settings` | Yes | Instance singleton; Coolify >= v4.3.10; root-team token |
| `coolify_notification_telegram` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_notification_webhook` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_notification_ntfy` | Yes | Team singleton; Coolify >= v4.8.0 |
| `coolify_notification_gotify` | Yes | Team singleton. Skips below 4.8.0 and when GET /notifications/gotify is an unmatched 404 |
| `coolify_storage_backup_executions` | Yes | Skips when the probe 404 is unmatched, including a preview image that lacks the controller. Runs when the controller answers `Resource not found` for a fake parent |
| `coolify_notification_pushover` | Yes | Team singleton; Coolify >= v4.3.0 |
| `coolify_gitlab_app` | Unit | Requires Coolify >= v4.3.0 |
| `coolify_gitlab_apps` | Unit | Requires Coolify >= v4.3.0 |
| `coolify_gitea_apps` | Yes | Requires Coolify >= v4.7.0. Skips on older instances. Secrets are not in state |
| `coolify_vulnerabilities` | Yes | Requires Coolify >= v4.7.0. Skips on older instances |
| `coolify_resource_vulnerabilities` | Yes | Requires Coolify >= v4.7.0. Skips on older instances |
| `coolify_tag` | Unit | Requires Coolify >= v4.2.0 |
| `coolify_tags` | Unit | Requires Coolify >= v4.2.0 |
| `coolify_cloud_init_script` | Unit | Requires Coolify >= v4.3.0 |
| `coolify_cloud_init_scripts` | Unit | Requires Coolify >= v4.3.0 |
| `coolify_version` | Yes | |
| `coolify_health` | Yes | |
| `coolify_team` | Yes | |
| `coolify_teams` | Yes | |
| `coolify_team_members` | Yes | Via team test |
| `coolify_project` | Yes | |
| `coolify_projects` | Yes | |
| `coolify_application` | Yes | Via dockerfile app test |
| `coolify_applications` | Yes | Via dockerfile app test |
| `coolify_database` | Yes | Via postgresql test |
| `coolify_databases` | Yes | Via postgresql test |
| `coolify_deployment` | Yes | Via deployment test |
| `coolify_deployments` | Yes | Via deployment test |
| `coolify_environment` | Yes | |
| `coolify_environments` | Yes | |
| `coolify_environment_variable` | Yes | Via envvar test |
| `coolify_environment_variables` | Yes | Via envvar test |
| `coolify_integration_token` | No | Requires Coolify >= v4.6.0 |
| `coolify_integration_tokens` | No | Requires Coolify >= v4.6.0 |
| `coolify_private_key` | Yes | Via private_key test |
| `coolify_private_keys` | Yes | Via private_key test |
| `coolify_server` | Yes | By UUID |
| `coolify_servers` | Yes | |
| `coolify_server_resources` | Yes | |
| `coolify_server_domains` | Yes | |
| `coolify_server_validation` | Yes | |
| `coolify_service` | Yes | Via service test |
| `coolify_services` | Yes | Via service test |
| `coolify_service_applications` | Yes | Via service application test |
| `coolify_storage` | Yes | Via storage test |
| `coolify_storages` | Yes | Via storage test |
| `coolify_s3_storage` | Yes | Via s3_storage test; requires Coolify >= v4.3.0 |
| `coolify_s3_storages` | Yes | Via s3_storage test; requires Coolify >= v4.3.0 |
| `coolify_scheduled_task` | Yes | Via scheduled_task test |
| `coolify_scheduled_tasks` | Yes | Via scheduled_task test |
| `coolify_secret_manager_source` | No | Requires Coolify >= v4.6.0 |
| `coolify_cloud_token` | Yes | Via cloud_token test |
| `coolify_cloud_tokens` | Yes | Via cloud_token test |
| `coolify_resources` | Yes | |
| `coolify_task_executions` | Yes | May return empty list |
| `coolify_application_logs` | Yes | May return empty list |
| `coolify_backup_executions` | Yes | May return empty list |
| `coolify_github_app` | Yes | Singular lookup by numeric ID |
| `coolify_github_apps` | Yes | Paired with github_app resource |
| `coolify_github_app_repositories` | Yes | ExpectError without live repository-access fixture credentials |
| `coolify_github_app_branches` | Yes | ExpectError without live repository-access fixture credentials |
| `coolify_hetzner_images` | Yes | Needs Hetzner token in Coolify |
| `coolify_hetzner_locations` | Yes | Needs Hetzner token in Coolify |
| `coolify_hetzner_server_types` | Yes | Needs Hetzner token in Coolify |
| `coolify_hetzner_ssh_keys` | Yes | Needs Hetzner token in Coolify |
| `coolify_hetzner_firewalls` | Yes | Needs Hetzner token in Coolify; Coolify >= v4.2.0 |
| `coolify_hetzner_networks` | Yes | Needs Hetzner token in Coolify; Coolify >= v4.2.0 |
| `coolify_hostinger_data_centers` | Yes | Needs `COOLIFY_HOSTINGER_TOKEN`; Coolify >= v4.5.0 |
| `coolify_hostinger_catalog` | Yes | Needs `COOLIFY_HOSTINGER_TOKEN`; Coolify >= v4.5.0 |
| `coolify_hostinger_templates` | Yes | Needs `COOLIFY_HOSTINGER_TOKEN`; Coolify >= v4.5.0 |
| `coolify_hostinger_ssh_keys` | Yes | Needs `COOLIFY_HOSTINGER_TOKEN`; Coolify >= v4.5.0 |
| `coolify_hostinger_post_install_scripts` | Yes | Needs `COOLIFY_HOSTINGER_TOKEN`; Coolify >= v4.5.0 |
| `coolify_server_docker_registries` | Yes | Coolify 4.4 tip only; skips when the registry route is absent |
| `coolify_application_metrics` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_database_metrics` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_server_metrics` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_application_traffic` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_service_traffic` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_service_activity` | Yes | Requires Coolify >= v4.8.0 |
| `coolify_environment_config_export` | Yes | Requires Coolify >= v4.8.0 and read:sensitive |
| `coolify_application_config_export` | Unit | Requires Coolify >= v4.8.0 and read:sensitive |
| `coolify_project_config_revisions` | Yes | Requires Coolify >= v4.8.0 |

### Coverage Summary

- **Resources**: 47/47 direct acceptance coverage
- **Data Sources**: 45/45 direct acceptance coverage
- **Total acceptance test functions**: 189

### Primary-field update coverage

When Coolify uses different validators on create vs update, a description-only
Update step will not catch a 422 on the primary field.

Known splits:

| Resource | Create vs update | Acc coverage |
|----------|------------------|--------------|
| `coolify_application_docker_image` | `DockerImageFormat` on create vs `dockerImageNameRules()` on PATCH | `TestAccDockerImageApplicationResource_CRUD` must change `docker_image` (#786) |
| All 9 `coolify_database_*` | Create POST accepts `limits_*`. Post-create PATCH sends remaining allow-list fields only. Coolify PATCH `$allowedFields` rejects `is_log_drain_enabled`, `is_include_timestamps`, `enable_ssl`, and other UI-only keys. | Every `TestAcc*DatabaseResource_CRUD` must set and update `limits_memory`. Shared mock PATCH must 422 extra keys. Guard: `TestDatabaseCRUDFiles_SetLimitsMemory`. |
| `coolify_application` (public git), `coolify_application_private_git`, `coolify_application_github_app` | PATCH accepts `ports_exposes`; description-only Update never proves that write path | Acc CRUD must change `ports_exposes` (3000 to 8080). Guard: `TestApplicationCRUDFiles_UpdatePrimaryField`. |
| `coolify_application_dockerfile` | Coolify may override `ports_exposes`; health check path is on PATCH `$allowedFields` | Acc CRUD must set and update `health_check_path`. Same guard as above. |
| `coolify_service` | Create POST accepts `type` plus compose fields. PATCH `$allowedFields` is name/description/compose/network/urls only. Extra keys 422. GET `applications` order can differ from HCL `urls`. | `TestAccServiceResource_CreateImport` must change `name`. `TestAccServiceResource_URLsOrder` sets two compose services with `urls` in reverse compose order. Guard: `TestServiceCRUDFiles_UpdatePrimaryField`. Write-path: `TestWriteCoverage_ServiceUpdateNoExtraKeys`. |

Description-only Update steps that remain (no known create/update validator
split on the primary field):

| Acc test | Update field |
|----------|----------------|
| `TestAccProjectResource_basic` | `description` |
| `TestAccEnvironmentResource_CRUD` | `description` |

Do not treat those as sufficient coverage if a new create/update validator
split is found. Add a primary-field Update step instead. Mocks must reject
keys the real Coolify controller would 422.

### Writable list flatten vs GET order

A Terraform `List` / `ListNested` on a resource is order-sensitive. If flatten
copies Coolify GET order and the API relation is unordered, apply fails with
"inconsistent result after apply" (#818).

Mocks that rebuild GET from the last POST body in the same order hide this.
A single-element list also hides it. Acc that never sets the list hides it.

Guard: `TestResourceListAttributes_HaveOrderPolicy`. Inventory:

| Attribute | Coolify GET | Policy |
|-----------|-------------|--------|
| `coolify_service.urls` | `applications` hasMany, no `orderBy` | Match by name; keep HCL order. Acc: `TestAccServiceResource_URLsOrder`. |
| `noindex_domains` (application family) | JSON array; write unique/normalize; usually keeps write order | Keep HCL order when the URL set matches (case-insensitive). |
| `docker_compose_domains` | Object map vs write array (string attr, not a list) | Semantic normalize + sort by service name (#652). |
| `coolify_envs_bulk.variables` | Env list | Terraform `Map`; order is not in state. |
| `hetzner_firewall_ids` / `hetzner_network_ids` | Not returned on GET | Create-only; flatten does not overwrite. |

When adding a resource list, add a flatten test whose mock GET returns a
different order than HCL (or document why GET cannot reorder it).

### Testing strategies for edge cases

| Category | Strategy |
|----------|----------|
| **Server registration** | Uses RFC 5737 documentation IP (192.0.2.1); server registers but is not reachable |
| **GitHub App** | Uses a Terraform-managed private key fixture plus placeholder OAuth fields; create and update work without repository access |
| **GitHub App repos/branches** | Uses `ExpectError` because the acceptance fixture does not include a live GitHub App installation token |
| **Private Git application** | Uses SSH URL with dummy key; registers metadata without cloning |
| **Hetzner data sources** | Zero-input parameterless calls; pass when Hetzner is configured in Coolify |
| **Runtime data** | application_logs, backup_executions, task_executions may return empty lists; test verifies the list attribute exists |
| **Database variants** | All 8 types (postgresql, mysql, mariadb, clickhouse, mongodb, redis, dragonfly, keydb) tested with identical CRUD pattern |

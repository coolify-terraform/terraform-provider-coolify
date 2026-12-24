package application

import (
	"context"
	"regexp"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// CommonAppAttrs returns the shared schema attributes for all application types.
func CommonAppAttrs(ctx context.Context, extra map[string]schema.Attribute) map[string]schema.Attribute {
	attrs := coreAppAttrs(ctx)
	mergeAttrs(attrs, extendedBuildDeployAttrs())
	mergeAttrs(attrs, extendedHealthCheckAttrs())
	mergeAttrs(attrs, securityNetworkAttrs())
	mergeAttrs(attrs, extra)
	attrs["delete_backups"] = applicationDeleteBackupsAttr()
	return attrs
}

func applicationDeleteBackupsAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "On destroy, also delete this application's storage backups on the server and on S3. Requires Coolify >= v4.7.7. v4.7.6 ignores the query, so destroy fails instead of leaving the backups behind. Default `false`.",
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(false),
	}
}

func mergeAttrs(dst, src map[string]schema.Attribute) {
	for k, v := range src {
		dst[k] = v
	}
}

// gitAppAttrs returns the shared schema attributes for Git-backed
// application resources. Keep dockerfile_location scoped here because the
// Dockerfile application resource uses the same attribute name for different
// semantics.
func gitAppAttrs(ctx context.Context, gitRepositoryDescription string, extra map[string]schema.Attribute) map[string]schema.Attribute {
	attrs := gitAppSourceAttrs(gitRepositoryDescription)
	mergeAttrs(attrs, extra)
	mergeAttrs(attrs, gitAppCommandAttrs())

	return CommonAppAttrs(ctx, attrs)
}

func gitAppSourceAttrs(gitRepositoryDescription string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"git_repository": schema.StringAttribute{
			MarkdownDescription: gitRepositoryDescription,
			Required:            true,
		},
		"git_branch": schema.StringAttribute{
			MarkdownDescription: "The Git branch to deploy (defaults to `main`).",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString("main"),
		},
		"build_pack": schema.StringAttribute{
			MarkdownDescription: "The build pack type. Valid values: `nixpacks`, `dockerfile`, `dockercompose`, `static`, `railpack`.",
			Required:            true,
			Validators: []validator.String{
				stringvalidator.OneOf("nixpacks", "dockerfile", "dockercompose", "static", "railpack"),
			},
		},
		"ports_exposes": schema.StringAttribute{
			MarkdownDescription: "The ports to expose, as a comma-separated list (e.g., `3000` or `3000,8080`).",
			Required:            true,
			Validators: []validator.String{
				stringvalidator.RegexMatches(regexp.MustCompile(`^\d+(,\d+)*$`), "must be a comma-separated list of port numbers (e.g., \"3000\" or \"3000,8080\")"),
			},
		},
		"dockerfile_location": schema.StringAttribute{
			MarkdownDescription: "The path to the Dockerfile, relative to the repository root.",
			Optional:            true,
		},
		"docker_compose_location": schema.StringAttribute{
			MarkdownDescription: "The path to the Docker Compose file within the application's base directory. Must start with `/`. When omitted, Coolify defaults to `/docker-compose.yaml`. Present on every Coolify version this provider supports (v4.1.0 and later); no version gate. Coolify uses this path when `build_pack = \"dockercompose\"`. Deployment reads `{base_directory}{docker_compose_location}`. To return to Coolify's default after a custom path, set `/docker-compose.yaml` in HCL. Omitting the attribute later does not clear the stored path.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(255),
				stringvalidator.RegexMatches(
					regexp.MustCompile(`^/[a-zA-Z0-9._\-/~@+]+$`),
					"must start with `/` and contain only letters, numbers, dots, hyphens, underscores, slashes, `~`, `@`, or `+`",
				),
			},
		},
		"docker_compose_custom_start_command": schema.StringAttribute{
			MarkdownDescription: "Custom `docker compose` start command used when `build_pack = \"dockercompose\"`. Coolify validates the value as a shell-safe command (max 255 characters, the column width; `&&` and `||` are allowed; `;`, `|`, `$`, backticks, and newlines are not). Present on every Coolify version this provider supports (v4.1.0 and later); no version gate. Deployment injects `--project-directory` when the command does not already include it. Omitting the attribute later does not clear the stored command.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(255),
				validate.ShellSafeCommand(),
			},
		},
		"docker_compose_custom_build_command": schema.StringAttribute{
			MarkdownDescription: "Custom `docker compose` build command used when `build_pack = \"dockercompose\"`. Coolify validates the value as a shell-safe command (max 255 characters, the column width; `&&` and `||` are allowed; `;`, `|`, `$`, backticks, and newlines are not). Present on every Coolify version this provider supports (v4.1.0 and later); no version gate. Deployment injects `--project-directory` when the command does not already include it. Omitting the attribute later does not clear the stored command.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(255),
				validate.ShellSafeCommand(),
			},
		},
		"dockerfile_target_build": schema.StringAttribute{
			MarkdownDescription: "Target stage for multi-stage Docker builds when `build_pack = \"dockerfile\"`. Must start with a letter or digit and may contain letters, digits, dots, hyphens, and underscores (max 128 characters). Coolify accepts this field on update only; the provider sends it in a post-create PATCH so the first apply converges. Present on every Coolify version this provider supports (v4.1.0 and later); no version gate. Omitting the attribute later does not clear the stored target.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(128),
				validate.DockerTarget(),
			},
		},
	}
}

func gitAppCommandAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"install_command": schema.StringAttribute{
			MarkdownDescription: "The command to run during the install phase. Omitting the attribute later does not clear the stored command.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"build_command": schema.StringAttribute{
			MarkdownDescription: "The command to run during the build phase. Omitting the attribute later does not clear the stored command.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"start_command": schema.StringAttribute{
			MarkdownDescription: "The command to run to start the application. Omitting the attribute later does not clear the stored command.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
}

// coreAppAttrs returns the core schema attributes (identity, status, limits,
// existing health checks, auto-deploy).
func coreAppAttrs(ctx context.Context) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true, Delete: true}),
		"uuid": schema.StringAttribute{
			MarkdownDescription: "The unique identifier of the application.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"name": schema.StringAttribute{
			MarkdownDescription: "The name of the application.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"description": schema.StringAttribute{
			MarkdownDescription: "A description of the application.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"project_uuid": schema.StringAttribute{
			MarkdownDescription: "The UUID of the project this application belongs to. Changing a known value forces a new resource. After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{flex.RequiresReplaceIfKnown()},
			Validators:          []validator.String{validate.UUID()},
		},
		"server_uuid": schema.StringAttribute{
			MarkdownDescription: "The UUID of the server to deploy the application on. Changing a known value forces a new resource. After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{flex.RequiresReplaceIfKnown()},
			Validators:          []validator.String{validate.UUID()},
		},
		"destination_uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the Coolify destination (Docker network) on the server. Create-only; " +
				"changing forces a new resource. Coolify requires this when the server has multiple destinations " +
				"and ignores a mismatched value when only one destination exists (it always uses that one). " +
				"Supported on application create for all Coolify versions this provider supports (v4.1.0+; field " +
				"is in `$allowedFields` on create, not update). When omitted on a multi-destination server, the " +
				"provider auto-resolves after Coolify returns the multi-destination error (prefers network " +
				"`coolify`). Manage destinations with `coolify_destination`. " +
				"Import cannot recover this value (GET returns `destination_id`/`destination_type`, not UUID). " +
				"Setting it after import stores the configuration value in place. Omit it unless you know the UUID: " +
				"a wrong value is kept, and changing a known value forces a new resource.",
			Optional:      true,
			PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()},
			Validators:    []validator.String{validate.UUID()},
		},
		"environment_name": schema.StringAttribute{MarkdownDescription: "Environment name. Defaults to `production` when `environment_uuid` is omitted. Set `environment_uuid` instead when the environment may be renamed. Changing a known name forces a new resource. Do not set both.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{flex.EnvironmentNamePlan()}},
		"environment_uuid": schema.StringAttribute{MarkdownDescription: "Environment UUID from `coolify_environment.uuid`. Create-only. Use this instead of `environment_name` so renaming the environment does not replace this resource. Setting this when `environment_name` is already stored, including after import, keeps the resource and drops the name from state. It does not move the resource. Changing a known UUID forces a new resource. Do not set both this and `environment_name`.", Optional: true, PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()}, Validators: []validator.String{validate.UUID()}},
		"domains": schema.StringAttribute{
			MarkdownDescription: "Application URL(s) as a comma-separated list of http:// or https:// URLs. " +
				"Coolify lowercases the scheme and host, removes spaces around commas, and stores an explicit port in `domain_port_overrides`. " +
				"Current Coolify hides that map on GET, so the provider keeps your URL when the only difference is that port. " +
				"Import stores the portless URL; the next apply restores the port from this configuration. A port changed only in the Coolify UI is not visible while the map is hidden. " +
				"When GET does return the map, the port is kept only when it matches the API URL, the override, or the application's default routing port (the first `ports_exposes` value, or port 80 for a static app), in that order. " +
				"A path, query, fragment, list-order, or different returned port is stored as Coolify returned it. " +
				"Empty string is allowed in Terraform (validator and PATCH body send `domains: \"\"`). " +
				"When omitted on create, Coolify may auto-generate a domain unless `autogenerate_domain` is false. " +
				"Clearing an existing FQDN with `domains = \"\"` depends on Coolify persisting empty domains as null fqdn " +
				"(tracked in #647 and [coollabsio/coolify#11116](https://github.com/coollabsio/coolify/issues/11116)). " +
				"If a live instance ignores the empty PATCH, recreate the application without `domains` and with `autogenerate_domain = false`.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:    []validator.String{validate.Domains()},
		},
		"status": schema.StringAttribute{
			MarkdownDescription: "The current status of the application (e.g., running, stopped, exited). Read-only.",
			Computed:            true,
		},
		// Resource limits
		"limits_memory": schema.StringAttribute{
			MarkdownDescription: "Memory limit (e.g., `512m`, `2g`).",
			Optional:            true,
		},
		"limits_memory_swap": schema.StringAttribute{
			MarkdownDescription: "Memory swap limit (e.g., `1g`).",
			Optional:            true,
		},
		"limits_memory_swappiness": schema.Int64Attribute{
			MarkdownDescription: "Memory swappiness (0-100).",
			Optional:            true,
		},
		"limits_memory_reservation": schema.StringAttribute{
			MarkdownDescription: "Memory reservation (e.g., `256m`).",
			Optional:            true,
		},
		"limits_cpus": schema.StringAttribute{
			MarkdownDescription: "CPU limit (e.g., `0.5`, `2`).",
			Optional:            true,
		},
		"limits_cpuset": schema.StringAttribute{
			MarkdownDescription: "CPU set restriction (e.g., `0-3`, `0,2`).",
			Optional:            true,
		},
		"limits_cpu_shares": schema.Int64Attribute{
			MarkdownDescription: "CPU shares (relative weight).",
			Optional:            true,
		},
		// Health checks
		"health_check_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether health checks are enabled. Coolify defaults to `false` for new applications.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"health_check_path": schema.StringAttribute{
			MarkdownDescription: "The URL path for health checks.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString("/"),
		},
		"health_check_port": schema.StringAttribute{
			MarkdownDescription: "The port for health checks.",
			Optional:            true,
		},
		"health_check_interval": schema.Int64Attribute{
			MarkdownDescription: "Health check interval in seconds.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(5),
		},
		"health_check_timeout": schema.Int64Attribute{
			MarkdownDescription: "Health check timeout in seconds.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(5),
		},
		"health_check_retries": schema.Int64Attribute{
			MarkdownDescription: "Number of health check retries.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(10),
		},
		"health_check_start_period": schema.Int64Attribute{
			MarkdownDescription: "Health check start period in seconds.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(5),
		},
		// Auto-deploy
		"is_auto_deploy_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether auto-deploy on push is enabled. Defaults to `true`. Coolify GET may omit the field; the provider treats a missing value as `true`.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
		},
		"redeploy_on_update": schema.BoolAttribute{
			MarkdownDescription: "When `true`, the application is automatically restarted after a Terraform update that changes any configuration field. This covers all non-immutable, non-computed attributes including `name`, `description`, network settings (`ports_exposes`, `ports_mappings`, `domains`), resource limits (`limits_*`), health checks, build settings (`build_pack`, `build_command`, `dockerfile_location`, `base_directory`), deployment commands, container settings (`custom_labels`, `custom_docker_run_options`, `custom_docker_build_options`, `custom_nginx_configuration`), security (`is_force_https_enabled`, HTTP basic auth), webhook secrets (`manual_webhook_secret_*`), auto-deploy and static site settings, and type-specific fields (e.g., `docker_image`). Only immutable fields (`project_uuid`, `server_uuid`, `environment_name`, `environment_uuid`, and `github_app_uuid` on `coolify_application_github_app`), computed-only fields (`status`, `preview_url_template`), and the `redeploy_on_update` flag itself are excluded. Defaults to `false`.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
	}
}

// extendedBuildDeployAttrs returns schema attributes for build, deploy, and static settings.
func extendedBuildDeployAttrs() map[string]schema.Attribute {
	attrs := map[string]schema.Attribute{
		"base_directory": schema.StringAttribute{
			MarkdownDescription: "The base directory for the application source code. Omitting the attribute later does not clear the stored path.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"publish_directory": schema.StringAttribute{
			MarkdownDescription: "The directory to publish for static sites. Omitting the attribute later does not clear the stored path.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"dockerfile": schema.StringAttribute{
			MarkdownDescription: "Inline Dockerfile content (base64 encoded). For `coolify_application_dockerfile` resources, use `dockerfile_location` instead; this field is only used by Git-backed application types that embed a Dockerfile inline. Create-only for git-backed apps: sent on Create POST. Coolify rejects it on PATCH (`This field is not allowed`). Changing it after apply replaces the application. GET often hides it (sensitive). After import, re-supply it in HCL or omit it (empty state is expected).",
			Optional:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"docker_registry_image_tag": schema.StringAttribute{
			MarkdownDescription: "The Docker registry image tag.",
			Optional:            true,
		},
		"docker_compose_domains": schema.StringAttribute{
			MarkdownDescription: dockerComposeDomainsDescription,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"git_commit_sha": schema.StringAttribute{
			MarkdownDescription: "The specific Git commit SHA to deploy.",
			Optional:            true,
		},
		"watch_paths": schema.StringAttribute{
			MarkdownDescription: "Paths to watch for changes (triggers auto-deploy). Omitting the attribute later does not clear the stored paths.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"redirect": schema.StringAttribute{
			MarkdownDescription: "Domain redirect mode. Valid values: `www`, `non-www`, `both`.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultRedirect),
			Validators:          []validator.String{stringvalidator.OneOf("www", "non-www", "both")},
		},
		"static_image": schema.StringAttribute{
			MarkdownDescription: "The Docker image to use for serving static sites.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultStaticImage),
		},
		"is_static": schema.BoolAttribute{
			MarkdownDescription: "Whether the application is a static site.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"is_spa": schema.BoolAttribute{
			MarkdownDescription: "Whether the application is a single-page application.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"is_preserve_repository_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether to preserve the full Git repository (instead of shallow clone).",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"use_build_server": schema.BoolAttribute{
			MarkdownDescription: "Whether to use a build server for building the application.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"is_preview_deployments_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether preview deployments (e.g. pull requests) are enabled for this application. " +
				"Requires Coolify >= v4.2.0. When omitted, Coolify defaults to `false`. " +
				"Against older instances the provider omits this field on write and emits a plan warning if it is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"use_build_secrets": schema.BoolAttribute{
			MarkdownDescription: "Whether to use Docker Build secrets for build-time environment variables. " +
				"Requires Coolify >= v4.2.0. When omitted, Coolify defaults to `false`. " +
				"Against older instances the provider omits this field on write and emits a plan warning if it is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"stop_grace_period": schema.Int64Attribute{
			MarkdownDescription: "Container stop grace period in seconds (Coolify application setting). " +
				"Valid range 1-3600. When null/omitted, Coolify uses its default stop behavior. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(1, 3600)},
		},

		"instant_deploy": schema.BoolAttribute{
			MarkdownDescription: "Whether to immediately deploy the application after creation. When `true`, Coolify triggers a deployment right away. When `false` (default), the application is created but not deployed.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
	}
	for k, v := range extendedRuntimeAttrs() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrs() {
		attrs[k] = v
	}
	return attrs
}

// extendedRuntimeAttrs returns create-only, computed runtime, and deploy-command fields.
func extendedRuntimeAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"autogenerate_domain": schema.BoolAttribute{
			MarkdownDescription: "Create-only. When `true` (Coolify default) and `domains` is empty, Coolify generates a public FQDN " +
				"(`https://{uuid}.{wildcard}` or `http://{uuid}.{server-ip}.sslip.io`). Set `false` for internal apps that must not get a Traefik host. " +
				"Ignored when `domains` is set. Not accepted on update; changing this after create has no effect and does not force replacement.",
			Optional: true,
			Computed: true,
			Default:  booldefault.StaticBool(true),
		},
		"preview_url_template": schema.StringAttribute{
			MarkdownDescription: "The URL template for preview deployments. Read-only until Coolify supports setting it on create or update.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"max_restart_count": schema.Int64Attribute{
			MarkdownDescription: "The maximum number of container restarts before Coolify stops the application. " +
				"Requires Coolify >= v4.3.0. Coolify >= v4.3.21 defaults to `0` (restart limit disabled). " +
				"Coolify v4.3.0 through v4.3.20 defaulted to `10`. " +
				"On Coolify < v4.3.0 the provider omits the key on write and emits a plan warning (it does not 422). " +
				"GET may still return `10` from the old column default; a configured value stays in state. " +
				"Import or GET that omits the field leaves the attribute null; there is no provider Default of `10`.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"restart_limit_reached": schema.BoolAttribute{
			MarkdownDescription: "Whether Coolify has stopped the application because `restart_count` reached `max_restart_count`. Computed runtime status. Requires Coolify >= v4.3.15 (not in tag v4.3.14).",
			Computed:            true,
		},
		"container_present": schema.BoolAttribute{
			MarkdownDescription: "Whether Coolify last observed the application container on the server. Computed runtime status. Requires Coolify >= v4.3.15 (not in tag v4.3.14).",
			Computed:            true,
		},
		"domain_port_overrides": schema.MapAttribute{
			ElementType:         types.Int64Type,
			MarkdownDescription: domainPortOverridesDescription,
			Computed:            true,
		},
		"pre_deployment_command": schema.StringAttribute{
			MarkdownDescription: "Command to run before deployment.",
			Optional:            true,
		},
		"pre_deployment_command_container": schema.StringAttribute{
			MarkdownDescription: "Container to run the pre-deployment command in.",
			Optional:            true,
		},
		"post_deployment_command": schema.StringAttribute{
			MarkdownDescription: "Command to run after deployment.",
			Optional:            true,
		},
		"post_deployment_command_container": schema.StringAttribute{
			MarkdownDescription: "Container to run the post-deployment command in.",
			Optional:            true,
		},
	}
}

// extendedHealthCheckAttrs returns schema attributes for extended health check settings.
func extendedHealthCheckAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"health_check_command": schema.StringAttribute{
			MarkdownDescription: "Custom health check command (used when type is `cmd`).",
			Optional:            true,
		},
		"health_check_host": schema.StringAttribute{
			MarkdownDescription: "The host for health checks.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultHealthCheckHost),
		},
		"health_check_method": schema.StringAttribute{
			MarkdownDescription: "The HTTP method for health checks.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultHealthCheckMeth),
			Validators:          []validator.String{stringvalidator.OneOf("GET", "HEAD", "POST", "OPTIONS")},
		},
		"health_check_response_text": schema.StringAttribute{
			MarkdownDescription: "Expected response text for health check validation.",
			Optional:            true,
		},
		"health_check_return_code": schema.Int64Attribute{
			MarkdownDescription: "Expected HTTP return code for health checks.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(defaultHealthCheckCode),
		},
		"health_check_scheme": schema.StringAttribute{
			MarkdownDescription: "The URL scheme for health checks.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultHealthCheckSchm),
			Validators:          []validator.String{stringvalidator.OneOf("http", "https")},
		},
		"health_check_type": schema.StringAttribute{
			MarkdownDescription: "The type of health check. Valid values: `http`, `cmd`.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString(defaultHealthCheckType),
			Validators:          []validator.String{stringvalidator.OneOf("http", "cmd")},
		},
	}
}

// securityNetworkAttrs returns schema attributes for network, security, auth, and webhook settings.
func securityNetworkAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"connect_to_docker_network": schema.BoolAttribute{
			MarkdownDescription: "Whether to connect the application to the Docker network.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"custom_docker_run_options": schema.StringAttribute{
			MarkdownDescription: "Custom Docker run options passed to the container.",
			Optional:            true,
			Validators: []validator.String{
				validate.NoShellMetachars(),
			},
		},
		"custom_labels": schema.StringAttribute{
			MarkdownDescription: "Custom Docker labels for the container. The provider accepts plain text or pre-encoded base64; encoding is handled automatically.",
			Optional:            true,
		},
		"custom_network_aliases": schema.StringAttribute{
			MarkdownDescription: "Custom network aliases for the container.",
			Optional:            true,
		},
		"custom_nginx_configuration": schema.StringAttribute{
			MarkdownDescription: "Custom Nginx configuration for the application. The provider accepts plain text or pre-encoded base64; encoding is handled automatically.",
			Optional:            true,
		},
		"ports_mappings": schema.StringAttribute{
			MarkdownDescription: "Port mappings in `host:container` format, comma-separated (e.g., `8080:80` or `8080:80,8443:443`).",
			Optional:            true,
			Validators: []validator.String{
				validate.PortMappings(),
			},
		},
		"force_domain_override": schema.BoolAttribute{
			MarkdownDescription: "Whether to force domain override.",
			Optional:            true,
		},
		"is_container_label_escape_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether container label escaping is enabled.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
		},
		"is_force_https_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether to force HTTPS for the application.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
		},
		"is_http_basic_auth_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether HTTP Basic Authentication is enabled.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"http_basic_auth_username": schema.StringAttribute{
			MarkdownDescription: "Username for HTTP Basic Authentication.",
			Optional:            true,
		},
		"http_basic_auth_password": schema.StringAttribute{
			MarkdownDescription: "Password for HTTP Basic Authentication.",
			Optional:            true,
			Sensitive:           true,
		},
		"manual_webhook_secret_bitbucket": schema.StringAttribute{
			MarkdownDescription: "Manual webhook secret for Bitbucket. Coolify auto-generates a value when omitted on create. GET returns the value only for tokens with root or `read:sensitive` permission; otherwise the provider preserves the configured state value.",
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"manual_webhook_secret_gitea": schema.StringAttribute{
			MarkdownDescription: "Manual webhook secret for Gitea. Coolify auto-generates a value when omitted on create. GET returns the value only for tokens with root or `read:sensitive` permission; otherwise the provider preserves the configured state value.",
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"manual_webhook_secret_github": schema.StringAttribute{
			MarkdownDescription: "Manual webhook secret for GitHub. Coolify auto-generates a value when omitted on create. GET returns the value only for tokens with root or `read:sensitive` permission; otherwise the provider preserves the configured state value.",
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"manual_webhook_secret_gitlab": schema.StringAttribute{
			MarkdownDescription: "Manual webhook secret for GitLab. Coolify auto-generates a value when omitted on create. GET returns the value only for tokens with root or `read:sensitive` permission; otherwise the provider preserves the configured state value.",
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrs returns Coolify APPLICATION_SETTING_FIELDS schema attrs.
func applicationSettingAttrs() map[string]schema.Attribute {
	attrs := applicationSettingAttrsV42()
	for k, v := range applicationSettingAttrsV43() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV44() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsAheadOfPin() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV45() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV451() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV46() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV47() {
		attrs[k] = v
	}
	for k, v := range applicationSettingAttrsV48() {
		attrs[k] = v
	}
	return attrs
}

// applicationSettingAttrsV48 is the Coolify >= v4.8.0 write set. No Default:
// older servers reject the keys, and a default would send them after import.
func applicationSettingAttrsV48() map[string]schema.Attribute {
	const needs48 = "Requires Coolify >= v4.8.0. On older instances the provider keeps the value in state and does not send it."
	return map[string]schema.Attribute{
		"replicas": schema.Int64Attribute{
			MarkdownDescription: "Number of containers on one server, from 1 to 20. Docker Compose does not use this. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:          []validator.Int64{int64validator.Between(1, 20)},
		},
		"load_balancer_strategy": schema.StringAttribute{
			MarkdownDescription: "How the proxy picks a replica. One of round_robin, least_connections, least_time, or client_ip. Docker Compose does not use this. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{stringvalidator.OneOf("round_robin", "least_connections", "least_time", "client_ip")},
		},
		"is_sticky_session_enabled": schema.BoolAttribute{
			MarkdownDescription: "Keep a visitor on one replica with a cookie. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"sticky_session_cookie_name": schema.StringAttribute{
			MarkdownDescription: "Name of the sticky session cookie. Lowercase letters, digits, hyphen, and underscore, starting with a letter, at most 64 characters. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`), "must start with a lowercase letter and contain only lowercase letters, digits, hyphens, and underscores"),
			},
		},
		"sticky_session_max_age": schema.Int64Attribute{
			MarkdownDescription: "Seconds the sticky session cookie lasts, from 60 to 31536000. Coolify treats a JSON null as a cookie that lasts until the browser closes. Omitting this attribute keeps the stored value. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:          []validator.Int64{int64validator.Between(60, 31536000)},
		},
		"is_pr_deployments_public_approval_required": schema.BoolAttribute{
			MarkdownDescription: "With public pull request deployments, each commit of a pull request from a fork waits for an admin to approve it. Set to false to deploy fork pull requests without approval. Coolify's stored default is true. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"use_production_values_in_previews": schema.BoolAttribute{
			MarkdownDescription: "Copy the value of a new production environment variable to its preview copy. When false, the preview copy is empty. Coolify's stored default is true. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"ip_allowlist": schema.StringAttribute{
			MarkdownDescription: "Comma-separated IP addresses or CIDR ranges allowed to reach the application through the proxy. An empty string allows everyone. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"custom_docker_build_options": schema.StringAttribute{
			MarkdownDescription: "Arguments passed to docker build. Coolify accepts `--add-host`, `--build-arg`, `--cache-from`, `--cache-to`, `--label`, `--no-cache-filter`, `--platform`, `--pull`, `--shm-size`, and `--ulimit`. A value follows the option, or use `option=value`. `{{COOLIFY_BRANCH}}`, `{{COOLIFY_RESOURCE_UUID}}`, and `{{SOURCE_COMMIT}}` are replaced when the image is built. At most 2000 characters. Coolify hides this value on read unless the API token can read sensitive fields (`read:sensitive` or root); the provider keeps the configured value. An empty string clears it. " + needs48,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{validate.DockerBuildOptions()},
		},
	}
}

// applicationSettingAttrsV451 is the Coolify >= v4.5.1 write set. No Default:
// v4.5.0 rejects the key, and a default would send it after import.
func applicationSettingAttrsV451() map[string]schema.Attribute {
	const needs451 = "Requires Coolify >= v4.5.1. On older instances the provider keeps the value in state and does not send it."
	return map[string]schema.Attribute{
		"rolling_update_drain_seconds": schema.Int64Attribute{
			MarkdownDescription: "Seconds to wait after the new container is healthy before old containers stop during a rolling update. `0` turns the wait off. On create, leaving it unset lets Coolify use `5`. Removing the attribute later does not clear a stored value; set `5` to restore that default, or `0` to turn the wait off. Requires Coolify >= v4.5.1. On older instances the provider keeps the value in state and does not send it.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:          []validator.Int64{int64validator.Between(0, 300)},
		},
		"include_coolify_default_variables": schema.BoolAttribute{
			MarkdownDescription: "Include Coolify's default environment variables in this application. " + needs451,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_container_label_readonly_enabled": schema.BoolAttribute{
			MarkdownDescription: "Mark generated container labels read-only. Coolify's stored default is true. " + needs451,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrsV47 is the Coolify >= v4.7.0 write set. No Default:
// older servers reject the keys, and a default would send them after import.
func applicationSettingAttrsV47() map[string]schema.Attribute {
	const needs47 = "Requires Coolify >= v4.7.0. On older instances, including 4.7 pre-releases, the provider keeps the value in state and does not send it."
	return map[string]schema.Attribute{
		"gitea_app_uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the Gitea app that clones this repository. Coolify accepts it on create and on update for a public Git repository or a Git app. Docker image, Dockerfile, and private deploy-key applications reject it. Do not set it together with `github_app_uuid`. " + needs47,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{validate.UUID()},
		},
		"include_network_hosts_in_build": schema.BoolAttribute{
			MarkdownDescription: "Add containers on the destination network as build hosts (`--add-host`). Coolify's stored default is true. Turn it off to keep the build cache when those containers change. " + needs47,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_auto_cancel_queued_deployments_enabled": schema.BoolAttribute{
			MarkdownDescription: "Cancel queued deployments of this application when a newer one is requested. Coolify's stored default is true. " + needs47,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_auto_cancel_building_deployments_enabled": schema.BoolAttribute{
			MarkdownDescription: "Cancel a deployment that is already building when a newer one is requested. Coolify's stored default is false. " + needs47,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_image_scan_enabled": schema.BoolAttribute{
			MarkdownDescription: "Scan this application's images for vulnerabilities. Coolify's stored default is true. " + needs47,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrsV46 is the Coolify >= v4.6.0 write set. No Default:
// older servers reject the keys, and a default would send them after import.
func applicationSettingAttrsV46() map[string]schema.Attribute {
	const needs46 = "Requires Coolify >= v4.6.0. On older instances, including 4.6 release candidates, the provider keeps the value in state and does not send it."
	return map[string]schema.Attribute{
		"git_https_username": schema.StringAttribute{
			MarkdownDescription: "HTTPS Git username for a private repository that is not a GitHub App. At most 255 characters. A colon or a line break is rejected. " + needs46,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(255),
				stringvalidator.RegexMatches(regexp.MustCompile(`^[^:\r\n]*$`), "must not contain a colon or a line break"),
			},
		},
		"git_https_password": schema.StringAttribute{
			MarkdownDescription: "HTTPS Git password or token. At most 2048 characters. A line break is rejected. Coolify stores it encrypted and does not return it on GET, so the provider keeps the configured value. After import the value is empty until you set it again. " + needs46,
			Optional:            true,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(2048),
				stringvalidator.RegexMatches(regexp.MustCompile(`^[^\r\n]*$`), "must not contain a line break"),
			},
		},
	}
}

// applicationSettingAttrsV45 is the Coolify >= v4.5.0 write set. No Default:
// older servers reject the keys, and a default would send them after import.
func applicationSettingAttrsV45() map[string]schema.Attribute {
	const needs45 = "Requires Coolify >= v4.5.0. On older instances the provider keeps the value in state and does not send it."
	return map[string]schema.Attribute{
		"http_basic_auth_hash_algorithm": schema.StringAttribute{
			MarkdownDescription: "HTTP basic auth password hash algorithm (`bcrypt` or `argon2id`). " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{stringvalidator.OneOf("bcrypt", "argon2id")},
		},
		"http_basic_auth_argon2id_memory_cost": schema.Int64Attribute{
			MarkdownDescription: "Argon2id memory cost in KiB for HTTP basic auth. " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"http_basic_auth_argon2id_time_cost": schema.StringAttribute{
			MarkdownDescription: "Argon2id time cost (iterations) for HTTP basic auth. Coolify returns an integer. The provider stores the decimal text. " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"http_basic_auth_bcrypt_cost": schema.StringAttribute{
			MarkdownDescription: "Bcrypt cost for HTTP basic auth. Coolify returns an integer. The provider stores the decimal text. " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"is_permanent_redirect_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether HTTP redirects are permanent. " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"redact_all_env_values_in_logs": schema.BoolAttribute{
			MarkdownDescription: "Whether environment values are redacted in application logs. " + needs45,
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrsV42 is the Coolify >= v4.2.0 APPLICATION_SETTING_FIELDS set.
func applicationSettingAttrsV42() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"is_git_submodules_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether Git submodules are fetched during clone. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_git_lfs_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether Git LFS objects are fetched during clone. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_git_shallow_clone_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether Git uses a shallow clone. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"disable_build_cache": schema.BoolAttribute{
			MarkdownDescription: "Whether to disable the Docker build cache for this application. Coolify default is `false`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"inject_build_args_to_dockerfile": schema.BoolAttribute{
			MarkdownDescription: "Whether to inject build arguments into the Dockerfile. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"include_source_commit_in_build": schema.BoolAttribute{
			MarkdownDescription: "Whether to include the source commit SHA in the build. Coolify default is `false`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_env_sorting_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether environment variables are sorted. Coolify default is `false`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_pr_deployments_public_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether preview deployments from public pull requests are enabled. Coolify default is `false`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"docker_images_to_keep": schema.Int64Attribute{
			MarkdownDescription: "Number of Docker images to keep for this application. Coolify default is `2`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			Validators:    []validator.Int64{int64validator.AtLeast(0)},
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"is_gzip_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether gzip compression is enabled for the application proxy. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_stripprefix_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether path prefix stripping is enabled for the application proxy. Coolify default is `true`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_raw_compose_deployment_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether raw Docker Compose deployment mode is enabled. Coolify default is `false`. " +
				"Writing this requires Coolify >= v4.2.0, where it is on the application endpoints' allow list; against older instances the provider omits it on write and emits a plan warning if the attribute is set, rather than fail the whole request with 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrsV43 is Coolify >= v4.3.0 settings + noindex_domains.
// No schema Default: older Coolify rejects these on write after import if Default forces a plan.
func applicationSettingAttrsV43() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"is_log_drain_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether log drain is enabled for this application. Coolify default is `false`. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_gpu_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether GPU support is enabled for this application. Coolify default is `false`. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"gpu_driver": schema.StringAttribute{
			MarkdownDescription: "GPU driver for the application container (Coolify default `nvidia`). " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"gpu_count": schema.StringAttribute{
			MarkdownDescription: "Number of GPUs to allocate (string form as accepted by Coolify). " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"gpu_device_ids": schema.StringAttribute{
			MarkdownDescription: "Comma-separated GPU device IDs to pass to the container. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"gpu_options": schema.StringAttribute{
			MarkdownDescription: "Additional GPU options string for the application container. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"is_consistent_container_name_enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether Coolify uses a consistent container name for this application. Coolify default is `false`. " +
				"Set to `true` for apps that keep an exclusive file lock on a persistent volume (SQLite, DuckDB, LMDB, BoltDB). " +
				"A fixed name makes Docker refuse a second container on the same mounts, so Coolify falls back to stop-then-start instead of a rolling update that would leave the new container unable to open the store while still reporting a successful deploy. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"custom_internal_name": schema.StringAttribute{
			MarkdownDescription: "Custom internal container name for the application. " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"noindex_domains": schema.ListAttribute{
			ElementType: types.StringType,
			MarkdownDescription: "Subset of application domain URLs served with an `X-Robots-Tag: noindex, nofollow` response header " +
				"(keeps them out of search engines). Entries that are not among the application domains are ignored by Coolify. " +
				"Read-back keeps this list's configured order when Coolify returns the same URLs (possibly reordered or with different host casing). " +
				"Requires Coolify >= v4.3.0. Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
		},
	}
}

// applicationSettingAttrsV44 is Coolify >= 4.4 tip (not v4.4-rc.1 or v4.3.23).
func applicationSettingAttrsV44() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"custom_container_name_prefix": schema.StringAttribute{
			MarkdownDescription: "Prefix for generated container names (`prefix-20260908T141530` instead of `{uuid}-timestamp`). " +
				"Coolify slugifies the value and requires it to be unique across the instance. Use a lowercase slug (`my-api`). " +
				"Maximum 30 characters. Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). " +
				"Against older instances the provider omits it on write and emits a plan warning if the attribute is set.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(30),
				stringvalidator.RegexMatches(
					regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`),
					"must be a lowercase slug (letters, digits, hyphens), e.g. \"my-api\"",
				),
			},
		},
	}
}

// applicationSettingAttrsAheadOfPin is traefik_certificate_resolver.
// Coolify tag v4.4.6 rejects the key. Main after that tag accepts it and
// still reports version 4.4.6, so this attribute is not version-gated.
func applicationSettingAttrsAheadOfPin() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"traefik_certificate_resolver": schema.StringAttribute{
			MarkdownDescription: "Traefik certificate resolver for this application. Null uses the server setting. " +
				"\"none\" turns the resolver off. Letters, digits, underscore, and hyphen only, at most 255 characters. " +
				"Coolify tag v4.4.6 does not accept this key (it landed on main after that tag, and that main still reports version 4.4.6). " +
				"Leave it unset on v4.4.6 and older. Setting it on those servers returns 422.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(255),
				stringvalidator.RegexMatches(
					regexp.MustCompile(`^[A-Za-z0-9_-]+$`),
					"must contain only letters, digits, underscores, and hyphens",
				),
			},
		},
	}
}

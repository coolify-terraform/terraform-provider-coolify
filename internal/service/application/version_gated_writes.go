package application

import (
	"fmt"
	"sort"
	"strings"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// versionGatedWriteAttrSummary is the shared human-facing summary for #663.
const versionGatedWriteAttrSummary = "Coolify version cannot write some application settings"

// configuredVersionGatedWriteAttrs returns Terraform attribute names that the
// practitioner has set (non-null, non-unknown) and that Coolify only accepts on
// write when SupportsApplicationSettings is true (Coolify >= v4.2.0).
//
// Must stay aligned with client.ApplicationSettingsWriteJSONKeys /
// clearApplicationSettings (v4.2.0 portion).
func configuredVersionGatedWriteAttrs(f commonAppFields) []string {
	var names []string
	appendBool := func(name string, v *types.Bool) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendInt := func(name string, v *types.Int64) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}

	// v4.2.0 literal allow-list fields.
	appendBool("is_preview_deployments_enabled", f.IsPreviewDeploymentsEnabled)
	appendBool("use_build_secrets", f.UseBuildSecrets)
	// APPLICATION_SETTING_FIELDS (v4.2.0 set).
	appendBool("is_git_submodules_enabled", f.IsGitSubmodulesEnabled)
	appendBool("is_git_lfs_enabled", f.IsGitLfsEnabled)
	appendBool("is_git_shallow_clone_enabled", f.IsGitShallowCloneEnabled)
	appendBool("disable_build_cache", f.DisableBuildCache)
	appendBool("inject_build_args_to_dockerfile", f.InjectBuildArgsToDockerfile)
	appendBool("include_source_commit_in_build", f.IncludeSourceCommitInBuild)
	appendBool("is_env_sorting_enabled", f.IsEnvSortingEnabled)
	appendBool("is_pr_deployments_public_enabled", f.IsPrDeploymentsPublicEnabled)
	appendInt("stop_grace_period", f.StopGracePeriod)
	appendInt("docker_images_to_keep", f.DockerImagesToKeep)
	appendBool("is_gzip_enabled", f.IsGzipEnabled)
	appendBool("is_stripprefix_enabled", f.IsStripprefixEnabled)
	appendBool("is_raw_compose_deployment_enabled", f.IsRawComposeDeploymentEnabled)

	sort.Strings(names)
	return names
}

// configuredVersionGatedV43WriteAttrs returns Terraform attribute names set in
// config that Coolify only accepts on write when SupportsApplicationSettingsV43
// is true (Coolify >= v4.3.0).
//
// Must stay aligned with client.ApplicationSettingsV43WriteJSONKeys.
func configuredVersionGatedV43WriteAttrs(f commonAppFields) []string {
	var names []string
	appendBool := func(name string, v *types.Bool) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendStr := func(name string, v *types.String) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendList := func(name string, v *types.List) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendInt := func(name string, v *types.Int64) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}

	appendBool("is_log_drain_enabled", f.IsLogDrainEnabled)
	appendBool("is_gpu_enabled", f.IsGpuEnabled)
	appendStr("gpu_driver", f.GpuDriver)
	appendStr("gpu_count", f.GpuCount)
	appendStr("gpu_device_ids", f.GpuDeviceIds)
	appendStr("gpu_options", f.GpuOptions)
	appendBool("is_consistent_container_name_enabled", f.IsConsistentContainerNameEnabled)
	appendStr("custom_internal_name", f.CustomInternalName)
	appendList("noindex_domains", f.NoindexDomains)
	appendInt("max_restart_count", f.MaxRestartCount)

	sort.Strings(names)
	return names
}

// configuredVersionGatedV44WriteAttrs returns Terraform attribute names set in
// config that Coolify only accepts on write when SupportsApplicationSettingsV44
// is true (Coolify >= 4.4 tip, not v4.4-rc.1).
func configuredVersionGatedV44WriteAttrs(f commonAppFields) []string {
	var names []string
	if f.CustomContainerNamePrefix != nil && !f.CustomContainerNamePrefix.IsNull() && !f.CustomContainerNamePrefix.IsUnknown() {
		names = append(names, "custom_container_name_prefix")
	}
	return names
}

// rejectGiteaAppUUID reports a plan error when this application type cannot
// send gitea_app_uuid. Coolify returns 422 for Docker image, inline Dockerfile,
// and deploy-key applications.
func rejectGiteaAppUUID(v types.String, diags *diag.Diagnostics) {
	if diags == nil || v.IsNull() || v.IsUnknown() || strings.TrimSpace(v.ValueString()) == "" {
		return
	}
	diags.AddAttributeError(
		path.Root("gitea_app_uuid"),
		"gitea_app_uuid is not valid for this application",
		"Coolify accepts gitea_app_uuid on a public Git repository or a Git app. Docker image, Dockerfile, and private deploy-key applications reject it.",
	)
}

// warnUnsupportedApplicationSettingsWrites adds a plan/apply warning when the
// connected Coolify is older than the gate for configured fields. Values stay
// in Terraform state; the client strips them on PATCH (see #662 / #663).
func warnUnsupportedApplicationSettingsWrites(c *client.Client, f commonAppFields, diags *diag.Diagnostics) {
	if diags == nil || c == nil {
		return
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	if !c.SupportsApplicationSettings() {
		names := configuredVersionGatedWriteAttrs(f)
		// On < 4.2.0 the v4.3 and v4.4 fields are also withheld.
		names = append(names, configuredVersionGatedV43WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV44WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV45WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV451WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV46WriteAttrs(f)...)
		sort.Strings(names)
		if len(names) > 0 {
			diags.AddWarning(
				versionGatedWriteAttrSummary,
				fmt.Sprintf(
					"This Coolify instance (%s) is older than v4.2.0, which is required to write: %s. "+
						"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
						"Upgrade Coolify to v4.2.0 or later (v4.3.0 for GPU, log drain, and noindex fields, 4.4 for custom_container_name_prefix, v4.5.0 for HTTP basic auth hash settings and log redaction), or remove these attributes from configuration.",
					ver,
					strings.Join(names, ", "),
				),
			)
		}
		return
	}
	if !c.SupportsApplicationSettingsV43() {
		names := configuredVersionGatedV43WriteAttrs(f)
		names = append(names, configuredVersionGatedV44WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV45WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV451WriteAttrs(f)...)
		names = append(names, configuredVersionGatedV46WriteAttrs(f)...)
		sort.Strings(names)
		if len(names) == 0 {
			return
		}
		diags.AddWarning(
			versionGatedWriteAttrSummary,
			fmt.Sprintf(
				"This Coolify instance (%s) is older than v4.3.0, which is required to write: %s. "+
					"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
					"Upgrade Coolify to v4.3.0 or later (4.4 for custom_container_name_prefix, v4.5.0 for HTTP basic auth hash settings and log redaction), or remove these attributes from configuration.",
				ver,
				strings.Join(names, ", "),
			),
		)
		return
	}
	if !c.SupportsApplicationSettingsV44() {
		names := configuredVersionGatedV44WriteAttrs(f)
		if len(names) > 0 {
			diags.AddWarning(
				versionGatedWriteAttrSummary,
				fmt.Sprintf(
					"This Coolify instance (%s) is older than 4.4, which is required to write: %s. "+
						"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
						"Upgrade Coolify to 4.4 or later (not v4.4-rc.1), or remove these attributes from configuration.",
					ver,
					strings.Join(names, ", "),
				),
			)
		}
	}
	if !c.SupportsCoolify45() {
		names := configuredVersionGatedV45WriteAttrs(f)
		if len(names) > 0 {
			diags.AddWarning(
				versionGatedWriteAttrSummary,
				fmt.Sprintf(
					"This Coolify instance (%s) is older than v4.5.0, which is required to write: %s. "+
						"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
						"Upgrade Coolify to v4.5.0 or later, or remove these attributes from configuration.",
					ver,
					strings.Join(names, ", "),
				),
			)
		}
	}
	if !c.SupportsCoolify451() {
		names := configuredVersionGatedV451WriteAttrs(f)
		if len(names) > 0 {
			diags.AddWarning(
				versionGatedWriteAttrSummary,
				fmt.Sprintf(
					"This Coolify instance (%s) is older than v4.5.1, which is required to write: %s. "+
						"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
						"Upgrade Coolify to v4.5.1 or later, or remove these attributes from configuration.",
					ver,
					strings.Join(names, ", "),
				),
			)
		}
	}
	warnUnsupportedCoolify46Writes(c, f, diags, ver)
	warnUnsupportedCoolify47Writes(c, f, diags, ver)
	warnUnsupportedCoolify48Writes(c, f, diags, ver)
}

func warnUnsupportedCoolify46Writes(c *client.Client, f commonAppFields, diags *diag.Diagnostics, ver string) {
	if c.SupportsCoolify46() {
		return
	}
	names := configuredVersionGatedV46WriteAttrs(f)
	if len(names) == 0 {
		return
	}
	diags.AddWarning(
		versionGatedWriteAttrSummary,
		fmt.Sprintf(
			"This Coolify instance (%s) is older than v4.6.0, which is required to write: %s. "+
				"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
				"Upgrade Coolify to v4.6.0 or later, or remove these attributes from configuration.",
			ver,
			strings.Join(names, ", "),
		),
	)
}

func configuredVersionGatedV45WriteAttrs(f commonAppFields) []string {
	var names []string
	appendStr := func(name string, v *types.String) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendBool := func(name string, v *types.Bool) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendInt := func(name string, v *types.Int64) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendStr("http_basic_auth_hash_algorithm", f.HTTPBasicAuthHashAlgorithm)
	appendInt("http_basic_auth_argon2id_memory_cost", f.HTTPBasicAuthArgon2idMemoryCost)
	appendStr("http_basic_auth_argon2id_time_cost", f.HTTPBasicAuthArgon2idTimeCost)
	appendStr("http_basic_auth_bcrypt_cost", f.HTTPBasicAuthBcryptCost)
	appendBool("is_permanent_redirect_enabled", f.IsPermanentRedirectEnabled)
	appendBool("redact_all_env_values_in_logs", f.RedactAllEnvValuesInLogs)
	sort.Strings(names)
	return names
}

func configuredVersionGatedV451WriteAttrs(f commonAppFields) []string {
	var names []string
	if f.RollingUpdateDrainSeconds != nil && !f.RollingUpdateDrainSeconds.IsNull() && !f.RollingUpdateDrainSeconds.IsUnknown() {
		names = append(names, "rolling_update_drain_seconds")
	}
	if f.IncludeCoolifyDefaultVariables != nil && !f.IncludeCoolifyDefaultVariables.IsNull() && !f.IncludeCoolifyDefaultVariables.IsUnknown() {
		names = append(names, "include_coolify_default_variables")
	}
	if f.IsContainerLabelReadonlyEnabled != nil && !f.IsContainerLabelReadonlyEnabled.IsNull() && !f.IsContainerLabelReadonlyEnabled.IsUnknown() {
		names = append(names, "is_container_label_readonly_enabled")
	}
	return names
}

func warnUnsupportedCoolify47Writes(c *client.Client, f commonAppFields, diags *diag.Diagnostics, ver string) {
	if c.SupportsCoolify47() {
		return
	}
	names := configuredVersionGatedV47WriteAttrs(f)
	if len(names) == 0 {
		return
	}
	diags.AddWarning(
		versionGatedWriteAttrSummary,
		fmt.Sprintf(
			"This Coolify instance (%s) is older than v4.7.0, which is required to write: %s. "+
				"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
				"Upgrade Coolify to v4.7.0 or later, or remove these attributes from configuration.",
			ver,
			strings.Join(names, ", "),
		),
	)
}

func configuredVersionGatedV47WriteAttrs(f commonAppFields) []string {
	var names []string
	appendBool := func(name string, v *types.Bool) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	if f.GiteaAppUUID != nil && !f.GiteaAppUUID.IsNull() && !f.GiteaAppUUID.IsUnknown() {
		names = append(names, "gitea_app_uuid")
	}
	appendBool("include_network_hosts_in_build", f.IncludeNetworkHostsInBuild)
	appendBool("is_auto_cancel_queued_deployments_enabled", f.IsAutoCancelQueuedDeploymentsEnabled)
	appendBool("is_auto_cancel_building_deployments_enabled", f.IsAutoCancelBuildingDeploymentsEnabled)
	appendBool("is_image_scan_enabled", f.IsImageScanEnabled)
	sort.Strings(names)
	return names
}

func warnUnsupportedCoolify48Writes(c *client.Client, f commonAppFields, diags *diag.Diagnostics, ver string) {
	if c != nil && c.SupportsCoolify48() {
		return
	}
	names := configuredVersionGatedV48WriteAttrs(f)
	if len(names) == 0 {
		return
	}
	if ver == "" {
		ver = "unknown"
	}
	diags.AddWarning(
		versionGatedWriteAttrSummary,
		fmt.Sprintf(
			"This Coolify instance (%s) is older than v4.8.0, which is required to write: %s. "+
				"The provider will keep these values in Terraform state but will not send them to the Coolify API. "+
				"Upgrade Coolify to v4.8.0 or later, or remove these attributes from configuration.",
			ver,
			strings.Join(names, ", "),
		),
	)
}

func configuredVersionGatedV48WriteAttrs(f commonAppFields) []string {
	var names []string
	appendBool := func(name string, v *types.Bool) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendStr := func(name string, v *types.String) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendInt := func(name string, v *types.Int64) {
		if v != nil && !v.IsNull() && !v.IsUnknown() {
			names = append(names, name)
		}
	}
	appendInt("replicas", f.Replicas)
	appendStr("load_balancer_strategy", f.LoadBalancerStrategy)
	appendBool("is_sticky_session_enabled", f.IsStickySessionEnabled)
	appendStr("sticky_session_cookie_name", f.StickySessionCookieName)
	appendInt("sticky_session_max_age", f.StickySessionMaxAge)
	appendBool("is_pr_deployments_public_approval_required", f.IsPRDeploymentsPublicApprovalRequired)
	appendBool("use_production_values_in_previews", f.UseProductionValuesInPreviews)
	appendStr("ip_allowlist", f.IPAllowlist)
	appendStr("custom_docker_build_options", f.CustomDockerBuildOptions)
	sort.Strings(names)
	return names
}

func configuredVersionGatedV46WriteAttrs(f commonAppFields) []string {
	var names []string
	if f.GitHTTPSUsername != nil && !f.GitHTTPSUsername.IsNull() && !f.GitHTTPSUsername.IsUnknown() {
		names = append(names, "git_https_username")
	}
	if f.GitHTTPSPassword != nil && !f.GitHTTPSPassword.IsNull() && !f.GitHTTPSPassword.IsUnknown() {
		names = append(names, "git_https_password")
	}
	return names
}

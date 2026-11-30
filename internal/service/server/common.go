package server

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ServerCommonPtrs holds pointers to the model fields shared by all server
// resource types (coolify_server, coolify_server_hetzner).
type ServerCommonPtrs struct {
	UUID, Name, Description, IP, User, PrivateKeyUUID *types.String
	Port, ConcurrentBuilds, DynamicTimeout            *types.Int64
	DeploymentQueueLimit, ConnectionTimeout           *types.Int64
	ServerDiskUsageNotificationThreshold              *types.Int64
	ServerDiskUsageNotificationIntervalHours          *types.Int64
	ServerDiskUsageCheckFrequency                     *types.String
	IsBuildServer, IsReachable, IsUsable              *types.Bool
	ServerRole                                        *types.String
	// InstantValidate is per model. Each cloud commonPtrs must pass its own
	// InstantValidate pointer or update drops the change. Do not share
	// another struct's field.
	InstantValidate *types.Bool
	// Read-only extended settings returned by GET responses.
	WildcardDomain                    *types.String
	IsCloudFlareTunnel                *types.Bool
	ServerTimezone                    *types.String
	IsMetricsEnabled                  *types.Bool
	IsTerminalEnabled                 *types.Bool
	IsSentinelEnabled                 *types.Bool
	SentinelMetricsHistoryDays        *types.Int64
	SentinelMetricsRefreshRateSeconds *types.Int64
	SentinelPushIntervalSeconds       *types.Int64
	DockerCleanupFrequency            *types.String
	DockerCleanupThreshold            *types.Int64
	ForceDockerCleanup                *types.Bool
	DeleteUnusedVolumes               *types.Bool
	DeleteUnusedNetworks              *types.Bool
	GenerateExactLabels               *types.Bool
	ForceDisabled                     *types.Bool
	IsJumpServer                      *types.Bool
	IsSwarmManager                    *types.Bool
	IsSwarmWorker                     *types.Bool
	IsSentinelDebugEnabled            *types.Bool
	DisableApplicationImageRetention  *types.Bool
	SentinelToken                     *types.String
	SentinelCustomURL                 *types.String
	IsLogdrainAxiomEnabled            *types.Bool
	LogdrainAxiomAPIKey               *types.String
	LogdrainAxiomDatasetName          *types.String
	IsLogdrainCustomEnabled           *types.Bool
	LogdrainCustomConfig              *types.String
	LogdrainCustomConfigParser        *types.String
	IsLogdrainHighlightEnabled        *types.Bool
	LogdrainHighlightProjectID        *types.String
	IsLogdrainNewrelicEnabled         *types.Bool
	LogdrainNewrelicBaseURI           *types.String
	LogdrainNewrelicLicenseKey        *types.String
	ComposeVersion                    *types.String
	ComposeVersionCheckedAt           *types.String
	DockerVersion                     *types.String
	DockerVersionCheckedAt            *types.String
	BackupCompressionCPUPercentage    *types.Int64
	PublicIPv4                        *types.String
	PublicIPv6                        *types.String
	// WithholdCoolify451 keeps configured v4.5.1 server writes when Read
	// runs against an older instance.
	WithholdCoolify451 bool
}

// CommonServerAttrs returns the schema attributes shared by all server
// resource types. Callers pass type-specific attributes via extra which
// are merged into the returned map.
func CommonServerAttrs(ctx context.Context, extra map[string]schema.Attribute) map[string]schema.Attribute {
	attrs := map[string]schema.Attribute{
		"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true}),
		"uuid": schema.StringAttribute{
			MarkdownDescription: "The unique identifier of the server.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"name": schema.StringAttribute{
			MarkdownDescription: "The name of the server.",
			Required:            true,
		},
		"description": schema.StringAttribute{
			MarkdownDescription: "A description of the server. An empty string stays empty in Terraform state. Coolify stores null because empty strings are converted before validation. Omitting the attribute leaves it unset.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"port": schema.Int64Attribute{
			MarkdownDescription: "The SSH port of the server.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(22),
			Validators:          []validator.Int64{int64validator.Between(1, 65535)},
		},
		"user": schema.StringAttribute{
			MarkdownDescription: "The SSH user for connecting to the server.",
			Optional:            true,
			Computed:            true,
			Default:             stringdefault.StaticString("root"),
		},
		"private_key_uuid": schema.StringAttribute{
			MarkdownDescription: "The UUID of the private key used for SSH authentication. " +
				"Coolify GET often omits this field, so import leaves it empty. " +
				"Set the same UUID that is already on the server in HCL, or the next apply will PATCH a new SSH key.",
			Required:   true,
			Validators: []validator.String{validate.UUID()},
		},
		"is_build_server": schema.BoolAttribute{
			MarkdownDescription: "Whether this server is used only for building applications. " +
				"On Coolify >= 4.4 the API replaced this field with `server_role`; the provider " +
				"sends `server_role = build` when this is true and `server_role = both` when it changes to false. " +
				"A create that leaves this false omits `server_role`. " +
				"An explicit `server_role` wins over this mapping. " +
				"Keep this attribute for 4.3.x and for existing HCL.",
			Optional: true,
			Computed: true,
			Default:  booldefault.StaticBool(false),
		},
		"server_role": schema.StringAttribute{
			MarkdownDescription: "Server role: `deployment`, `build`, or `both`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). " +
				"Against older instances the provider omits it on write. " +
				"When set, this value is sent instead of mapping `is_build_server`.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:    []validator.String{stringvalidator.OneOf("deployment", "build", "both")},
		},
		"is_reachable": schema.BoolAttribute{
			MarkdownDescription: "Whether the server is currently reachable.",
			Computed:            true,
		},
		"is_usable": schema.BoolAttribute{
			MarkdownDescription: "Whether the server is currently usable for deployments.",
			Computed:            true,
		},
		"concurrent_builds": schema.Int64Attribute{
			MarkdownDescription: "How many deployments can run in parallel on this server.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(2),
			Validators:          []validator.Int64{int64validator.AtLeast(1)},
		},
		"dynamic_timeout": schema.Int64Attribute{
			MarkdownDescription: "Timeout in seconds for Docker operations (pull, build, health check) during deployment.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(3600),
			Validators:          []validator.Int64{int64validator.AtLeast(1)},
		},
		"deployment_queue_limit": schema.Int64Attribute{
			MarkdownDescription: "Maximum number of queued deployments (default 25).",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(25),
			Validators:          []validator.Int64{int64validator.AtLeast(1)},
		},
		"connection_timeout": schema.Int64Attribute{
			MarkdownDescription: "SSH connection timeout in seconds.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(10),
			Validators:          []validator.Int64{int64validator.Between(1, 300)},
		},
		"server_disk_usage_notification_threshold": schema.Int64Attribute{
			MarkdownDescription: "Disk usage percentage at which a notification is sent.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(80),
			Validators:          []validator.Int64{int64validator.Between(1, 100)},
		},
		"server_disk_usage_check_frequency": schema.StringAttribute{
			MarkdownDescription: "Cron or Coolify human schedule for how often disk usage is checked (e.g., `*/5 * * * *`, `daily`, `@daily`).",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{validate.CoolifyFrequency()},
		},
		"server_disk_usage_notification_interval_hours": schema.Int64Attribute{
			MarkdownDescription: "Minimum hours between high disk usage notifications (1-720). Coolify's default is 24. " +
				"Requires Coolify 4.4 tip (not v4.3.23 and not v4.4-rc.1). On older instances the value stays in state and is not sent.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(1, 720)},
		},
	}
	addExtendedSettingsAttrs(attrs)
	for k, v := range extra {
		attrs[k] = v
	}
	return attrs
}

// addExtendedSettingsAttrs adds read-only extended server settings returned by the API.
func addExtendedSettingsAttrs(attrs map[string]schema.Attribute) {
	addCoreExtendedSettingsAttrs(attrs)
	addLogdrainSettingsAttrs(attrs)
	addHostProbeVersionAttrs(attrs)
	addBackupCompressionAttrs(attrs)
}

func addCoreExtendedSettingsAttrs(attrs map[string]schema.Attribute) {
	const needs477 = "Requires Coolify >= v4.7.7. Setting this on Coolify v4.7.6 and older fails the apply. Omitting the attribute, or setting it to null, removes a stored address on the next apply. Setting or clearing this on localhost (host.docker.internal or the Coolify host) fails the apply, because Coolify ignores the write and still returns success."
	attrs["public_ipv4"] = schema.StringAttribute{
		MarkdownDescription: "Public IPv4 that DNS checks and DNS records use instead of the server IP, when Coolify reaches this server over a private network. " + needs477,
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{publicIPPlanModifier{}},
		Validators:          []validator.String{publicIPv4Validator{}},
	}
	attrs["public_ipv6"] = schema.StringAttribute{
		MarkdownDescription: "Public IPv6 that DNS checks and DNS records use instead of the server IP, when Coolify reaches this server over a private network. Coolify stores the compressed form, for example `2001:db8::10`. " + needs477,
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{publicIPPlanModifier{}},
		Validators:          []validator.String{publicIPv6Validator{}},
	}
	attrs["wildcard_domain"] = schema.StringAttribute{
		MarkdownDescription: "Wildcard domain URL used to generate domains for new resources on this server (for example `https://example.com`). " +
			"Null removes it. Requires Coolify >= v4.5.1. On older instances the provider keeps a configured value in state and does not send it. " +
			"Removing the attribute later does not clear a stored value.",
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators: []validator.String{
			stringvalidator.LengthAtMost(255),
			stringvalidator.RegexMatches(httpURLPattern, "must be an http or https URL"),
		},
	}
	attrs["is_cloudflare_tunnel"] = schema.BoolAttribute{
		MarkdownDescription: "Whether this server uses a Cloudflare Tunnel.",
		Computed:            true,
	}
	attrs["server_timezone"] = schema.StringAttribute{
		MarkdownDescription: "IANA timezone for scheduled tasks and backups on this server, for example `UTC` or `Europe/Berlin`. " +
			"Coolify's stored default is `UTC`. Requires Coolify >= v4.5.1. On older instances the provider keeps a configured value in state and does not send it. " +
			"Removing the attribute later does not clear a stored value.",
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators: []validator.String{
			stringvalidator.LengthAtMost(255),
			serverTimezoneValidator{},
		},
	}
	attrs["is_metrics_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether metrics collection is enabled on this server.",
		Computed:            true,
	}
	attrs["is_terminal_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether the web terminal is enabled for this server. " +
			"Requires Coolify >= v4.3.0. Coolify defaults to true.",
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
	attrs["is_sentinel_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether the Sentinel monitoring agent is enabled.",
		Computed:            true,
	}
	attrs["sentinel_metrics_history_days"] = schema.Int64Attribute{
		MarkdownDescription: "Number of days to retain Sentinel metrics.",
		Computed:            true,
	}
	attrs["sentinel_metrics_refresh_rate_seconds"] = schema.Int64Attribute{
		MarkdownDescription: "Sentinel metrics refresh rate in seconds.",
		Computed:            true,
	}
	attrs["sentinel_push_interval_seconds"] = schema.Int64Attribute{
		MarkdownDescription: "Interval in seconds between Sentinel metric pushes.",
		Computed:            true,
	}
	attrs["docker_cleanup_frequency"] = schema.StringAttribute{
		MarkdownDescription: "Cron expression for Docker cleanup schedule.",
		Computed:            true,
	}
	attrs["docker_cleanup_threshold"] = schema.Int64Attribute{
		MarkdownDescription: "Disk usage percentage threshold for Docker cleanup.",
		Computed:            true,
	}
	attrs["force_docker_cleanup"] = schema.BoolAttribute{
		MarkdownDescription: "Whether to force Docker cleanup regardless of disk usage.",
		Computed:            true,
	}
	attrs["delete_unused_volumes"] = schema.BoolAttribute{
		MarkdownDescription: "Whether to delete unused Docker volumes during cleanup.",
		Computed:            true,
	}
	attrs["delete_unused_networks"] = schema.BoolAttribute{
		MarkdownDescription: "Whether to delete unused Docker networks during cleanup.",
		Computed:            true,
	}
	attrs["generate_exact_labels"] = schema.BoolAttribute{
		MarkdownDescription: "Whether to generate exact Docker labels (removes extra labels from containers).",
		Computed:            true,
	}
	attrs["force_disabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether the server is force-disabled in Coolify. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["is_jump_server"] = schema.BoolAttribute{
		MarkdownDescription: "Whether this server is a jump host. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["is_swarm_manager"] = schema.BoolAttribute{
		MarkdownDescription: "Whether this server is a Docker Swarm manager. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["is_swarm_worker"] = schema.BoolAttribute{
		MarkdownDescription: "Whether this server is a Docker Swarm worker. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["is_sentinel_debug_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether Sentinel debug mode is enabled. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["disable_application_image_retention"] = schema.BoolAttribute{
		MarkdownDescription: "Whether application image retention is disabled. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["sentinel_token"] = schema.StringAttribute{
		MarkdownDescription: "Sentinel agent token. Sensitive; only returned when the API token can read secrets. Read-only.",
		Computed:            true,
		Sensitive:           true,
	}
	attrs["sentinel_custom_url"] = schema.StringAttribute{
		MarkdownDescription: "Custom Sentinel push URL. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
}

func addLogdrainSettingsAttrs(attrs map[string]schema.Attribute) {
	attrs["is_logdrain_axiom_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether Axiom log drain is enabled. Read-only (not on public server PATCH allow-list).",
		Computed:            true,
	}
	attrs["logdrain_axiom_api_key"] = schema.StringAttribute{
		MarkdownDescription: "Axiom API key for log drain. Sensitive; read-only.",
		Computed:            true,
		Sensitive:           true,
	}
	attrs["logdrain_axiom_dataset_name"] = schema.StringAttribute{
		MarkdownDescription: "Axiom dataset name for log drain. Read-only.",
		Computed:            true,
	}
	attrs["is_logdrain_custom_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether custom log drain is enabled. Read-only.",
		Computed:            true,
	}
	attrs["logdrain_custom_config"] = schema.StringAttribute{
		MarkdownDescription: "Custom log drain configuration. Sensitive; read-only.",
		Computed:            true,
		Sensitive:           true,
	}
	attrs["logdrain_custom_config_parser"] = schema.StringAttribute{
		MarkdownDescription: "Custom log drain config parser. Read-only.",
		Computed:            true,
	}
	attrs["is_logdrain_highlight_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether Highlight log drain is enabled. Read-only. Coolify 4.5.1 removed Highlight. Older instances still return this value. On 4.5.1 and later the API omits it and the provider stores null.",
		Computed:            true,
	}
	attrs["logdrain_highlight_project_id"] = schema.StringAttribute{
		MarkdownDescription: "Highlight project ID for log drain. Read-only. Coolify 4.5.1 removed Highlight. Older instances still return this value. On 4.5.1 and later the API omits it and the provider stores null.",
		Computed:            true,
	}
	attrs["is_logdrain_newrelic_enabled"] = schema.BoolAttribute{
		MarkdownDescription: "Whether New Relic log drain is enabled. Read-only.",
		Computed:            true,
	}
	attrs["logdrain_newrelic_base_uri"] = schema.StringAttribute{
		MarkdownDescription: "New Relic base URI for log drain. Read-only.",
		Computed:            true,
	}
	attrs["logdrain_newrelic_license_key"] = schema.StringAttribute{
		MarkdownDescription: "New Relic license key for log drain. Sensitive; read-only.",
		Computed:            true,
		Sensitive:           true,
	}
}

// addHostProbeVersionAttrs adds Coolify tip/main host probe fields (expected >= 4.3.2).
func addHostProbeVersionAttrs(attrs map[string]schema.Attribute) {
	attrs["compose_version"] = schema.StringAttribute{
		MarkdownDescription: "Docker Compose version reported by Coolify for this server (host probe). " +
			"Read-only; Populated on Coolify >= v4.3.2 when the host has been probed. Empty on older instances.",
		Computed: true,
	}
	attrs["compose_version_checked_at"] = schema.StringAttribute{
		MarkdownDescription: "When Coolify last checked the Compose version on this server. Read-only.",
		Computed:            true,
	}
	attrs["docker_version"] = schema.StringAttribute{
		MarkdownDescription: "Docker engine version reported by Coolify for this server (host probe). " +
			"Read-only; Populated on Coolify >= v4.3.2 when the host has been probed. Empty on older instances.",
		Computed: true,
	}
	attrs["docker_version_checked_at"] = schema.StringAttribute{
		MarkdownDescription: "When Coolify last checked the Docker version on this server. Read-only.",
		Computed:            true,
	}
}

// addBackupCompressionAttrs adds the Coolify >= v4.3.3 volume-backup
// CPU share. Public server PATCH accepts it from Coolify >= v4.5.1.
func addBackupCompressionAttrs(attrs map[string]schema.Attribute) {
	attrs["backup_compression_cpu_percentage"] = schema.Int64Attribute{
		MarkdownDescription: "Maximum CPU percentage backup compression can use. Coolify accepts 25, 50, 75, or 100. The stored default is 25. " +
			"Present on GET from Coolify >= v4.3.3. Writable on Coolify >= v4.5.1. On older instances the provider keeps a configured value in state and does not send it. " +
			"Removing the attribute later does not clear a stored value.",
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		Validators:    []validator.Int64{int64validator.OneOf(25, 50, 75, 100)},
	}
}

var httpURLPattern = regexp.MustCompile(`^https?://\S+$`)

type serverTimezoneValidator struct{}

func (serverTimezoneValidator) Description(context.Context) string {
	return "must be a valid IANA timezone"
}

func (serverTimezoneValidator) MarkdownDescription(context.Context) string {
	return "must be a valid IANA timezone, for example `UTC` or `Europe/Berlin`"
}

type publicIPv4Validator struct{}

func (publicIPv4Validator) Description(context.Context) string { return "must be an IPv4 address" }

func (publicIPv4Validator) MarkdownDescription(context.Context) string {
	return "must be an IPv4 address"
}

func (publicIPv4Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueString()
	ip := net.ParseIP(raw)
	// Coolify's ipv4 rule rejects surrounding space and IPv4-mapped text.
	// ParseIP still accepts both, so check the string that will be sent.
	if raw != strings.TrimSpace(raw) || strings.Contains(raw, ":") || ip == nil || ip.To4() == nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid public IPv4", "public_ipv4 must be an IPv4 address.")
	}
}

type publicIPv6Validator struct{}

func (publicIPv6Validator) Description(context.Context) string { return "must be an IPv6 address" }

func (publicIPv6Validator) MarkdownDescription(context.Context) string {
	return "must be an IPv6 address"
}

func (publicIPv6Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueString()
	ip := net.ParseIP(raw)
	// Surrounding space fails Coolify's ipv6 rule. IPv4-mapped text is
	// still rejected here; Coolify would accept it as IPv6.
	if raw != strings.TrimSpace(raw) || ip == nil || ip.To4() != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid public IPv6", "public_ipv6 must be an IPv6 address.")
	}
}

// publicIPPlanModifier plans null when the attribute is omitted or null.
// That is how a stored address is cleared. Terraform does not distinguish
// an omitted optional value from an explicit null.
type publicIPPlanModifier struct{}

func (publicIPPlanModifier) Description(context.Context) string {
	return "Plans null when public_ipv4 or public_ipv6 is omitted, so a stored address is removed."
}

func (publicIPPlanModifier) MarkdownDescription(context.Context) string {
	return "Plans null when public_ipv4 or public_ipv6 is omitted, so a stored address is removed."
}

func (publicIPPlanModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() {
		resp.PlanValue = types.StringNull()
		return
	}
	resp.PlanValue = types.StringValue(canonicalPublicIP(req.ConfigValue.ValueString()))
}

// canonicalPublicIP matches Coolify's inet_ntop(inet_pton) for IPv6.
// IPv4 text is left unchanged. Go's IP.String uses the compressed form.
func canonicalPublicIP(raw string) string {
	ip := net.ParseIP(raw)
	if ip == nil || ip.To4() != nil {
		return raw
	}
	return ip.String()
}

func (serverTimezoneValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	name := strings.TrimSpace(req.ConfigValue.ValueString())
	if name == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid server timezone", "server_timezone must not be empty.")
		return
	}
	if _, err := time.LoadLocation(name); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid server timezone", "server_timezone must be a valid IANA timezone, for example UTC or Europe/Berlin.")
	}
}

// FlattenServerCommon sets the fields shared by all server resource types
// from the API response.
// NoteServerCoolifyVersion marks v4.5.1 server writes to keep on Read
// when the connected instance would reject them.
func NoteServerCoolifyVersion(c *client.Client, f *ServerCommonPtrs) {
	if f == nil {
		return
	}
	f.WithholdCoolify451 = c != nil && !c.SupportsCoolify451()
}

// WarnUnsupportedServerV451 tells the user when wildcard_domain,
// server_timezone, or backup_compression_cpu_percentage will stay in
// state and not be sent.
func WarnUnsupportedServerV451(c *client.Client, p ServerCommonPtrs, diags *diag.Diagnostics) {
	if diags == nil || c == nil || c.SupportsCoolify451() {
		return
	}
	var names []string
	if stringConfigured(p.WildcardDomain) {
		names = append(names, "wildcard_domain")
	}
	if stringConfigured(p.ServerTimezone) {
		names = append(names, "server_timezone")
	}
	if intConfigured(p.BackupCompressionCPUPercentage) {
		names = append(names, "backup_compression_cpu_percentage")
	}
	if len(names) == 0 {
		return
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	diags.AddWarning(
		"Coolify version cannot write some server settings",
		fmt.Sprintf(
			"This Coolify instance (%s) is older than v4.5.1, which is required to write: %s. "+
				"The provider will keep these values in Terraform state but will not send them. "+
				"Upgrade Coolify to v4.5.1 or later, or remove these attributes from configuration.",
			ver, strings.Join(names, ", "),
		),
	)
}

func FlattenServerCommon(srv *client.Server, f ServerCommonPtrs) {
	*f.UUID = types.StringValue(srv.UUID)
	*f.Name = types.StringValue(srv.Name)
	*f.Description = flex.StringFromAPI(srv.Description, *f.Description)
	priorIP := types.StringNull()
	if f.IP != nil {
		priorIP = *f.IP
	}
	*f.IP = types.StringValue(keepEquivalentServerIP(priorIP, srv.IP))
	*f.Port = types.Int64Value(int64(srv.Port))
	*f.User = types.StringValue(srv.User)
	// Only overwrite private_key_uuid when the API returns a non-empty
	// value. The GET response omits this field, which would cause
	// "inconsistent result after apply" if we set it to "".
	if srv.PrivateKeyUUID != "" {
		*f.PrivateKeyUUID = types.StringValue(srv.PrivateKeyUUID)
	}
	*f.IsBuildServer = types.BoolValue(srv.IsBuildServer)
	*f.IsReachable = types.BoolValue(srv.IsReachable)
	*f.IsUsable = types.BoolValue(srv.IsUsable)
	role := srv.ServerRole
	if role == "" && srv.Settings != nil {
		role = srv.Settings.ServerRole
	}
	if f.ServerRole != nil {
		if role != "" {
			*f.ServerRole = types.StringValue(role)
		} else if f.ServerRole.IsUnknown() {
			*f.ServerRole = types.StringNull()
		}
	}
	if role == "build" && !srv.IsBuildServer {
		*f.IsBuildServer = types.BoolValue(true)
	}

	if srv.Settings != nil {
		connectionTimeout := srv.Settings.ConnectionTimeout
		if connectionTimeout == 0 {
			connectionTimeout = 10
		}
		*f.ConcurrentBuilds = types.Int64Value(int64(srv.Settings.ConcurrentBuilds))
		*f.DynamicTimeout = types.Int64Value(int64(srv.Settings.DynamicTimeout))
		*f.DeploymentQueueLimit = types.Int64Value(int64(srv.Settings.DeploymentQueueLimit))
		*f.ConnectionTimeout = types.Int64Value(int64(connectionTimeout))
		*f.ServerDiskUsageNotificationThreshold = types.Int64Value(int64(srv.Settings.ServerDiskUsageNotificationThreshold))
		*f.ServerDiskUsageCheckFrequency = flex.StringToFramework(srv.Settings.ServerDiskUsageCheckFrequency)
		flattenDiskInterval(srv.Settings.ServerDiskUsageNotificationIntervalHours, f.ServerDiskUsageNotificationIntervalHours)
		flattenExtendedSettings(srv.Settings, f)
	}
}

// flattenExtendedSettings sets the extended settings fields from the API response.
func flattenExtendedSettings(s *client.ServerSettings, f ServerCommonPtrs) {
	priorWildcard, keepWildcard := configuredString(f.WithholdCoolify451, f.WildcardDomain)
	priorTimezone, keepTimezone := configuredString(f.WithholdCoolify451, f.ServerTimezone)
	priorCPU, keepCPU := configuredInt(f.WithholdCoolify451, f.BackupCompressionCPUPercentage)
	*f.WildcardDomain = flex.StringToFramework(s.WildcardDomain)
	setNullableString(f.PublicIPv4, s.PublicIPv4)
	setNullableString(f.PublicIPv6, s.PublicIPv6)
	*f.IsCloudFlareTunnel = types.BoolValue(s.IsCloudFlareTunnel)
	*f.ServerTimezone = flex.StringToFramework(s.ServerTimezone)
	if keepWildcard {
		*f.WildcardDomain = priorWildcard
	}
	if keepTimezone {
		*f.ServerTimezone = priorTimezone
	}
	*f.IsMetricsEnabled = types.BoolValue(s.IsMetricsEnabled)
	*f.IsTerminalEnabled = types.BoolValue(s.IsTerminalEnabled)
	*f.IsSentinelEnabled = types.BoolValue(s.IsSentinelEnabled)
	*f.SentinelMetricsHistoryDays = types.Int64Value(int64(s.SentinelMetricsHistoryDays))
	*f.SentinelMetricsRefreshRateSeconds = types.Int64Value(int64(s.SentinelMetricsRefreshRateSeconds))
	*f.SentinelPushIntervalSeconds = types.Int64Value(int64(s.SentinelPushIntervalSeconds))
	*f.DockerCleanupFrequency = flex.StringToFramework(s.DockerCleanupFrequency)
	*f.DockerCleanupThreshold = types.Int64Value(int64(s.DockerCleanupThreshold))
	*f.ForceDockerCleanup = types.BoolValue(s.ForceDockerCleanup)
	*f.DeleteUnusedVolumes = types.BoolValue(s.DeleteUnusedVolumes)
	*f.DeleteUnusedNetworks = types.BoolValue(s.DeleteUnusedNetworks)
	*f.GenerateExactLabels = types.BoolValue(s.GenerateExactLabels)
	setBoolPtr(f.ForceDisabled, s.IsForceDisabled)
	setBoolPtr(f.IsJumpServer, s.IsJumpServer)
	setBoolPtr(f.IsSwarmManager, s.IsSwarmManager)
	setBoolPtr(f.IsSwarmWorker, s.IsSwarmWorker)
	setBoolPtr(f.IsSentinelDebugEnabled, s.IsSentinelDebugEnabled)
	setBoolPtr(f.DisableApplicationImageRetention, s.DisableApplicationImageRetention)
	setStringPtr(f.SentinelToken, s.SentinelToken)
	setStringPtr(f.SentinelCustomURL, s.SentinelCustomURL)
	setBoolPtr(f.IsLogdrainAxiomEnabled, s.IsLogdrainAxiomEnabled)
	setStringPtr(f.LogdrainAxiomAPIKey, s.LogdrainAxiomAPIKey)
	setStringPtr(f.LogdrainAxiomDatasetName, s.LogdrainAxiomDatasetName)
	setBoolPtr(f.IsLogdrainCustomEnabled, s.IsLogdrainCustomEnabled)
	setStringPtr(f.LogdrainCustomConfig, s.LogdrainCustomConfig)
	setStringPtr(f.LogdrainCustomConfigParser, s.LogdrainCustomConfigParser)
	setBoolPtrOptional(f.IsLogdrainHighlightEnabled, s.IsLogdrainHighlightEnabled)
	setStringPtr(f.LogdrainHighlightProjectID, s.LogdrainHighlightProjectID)
	setBoolPtr(f.IsLogdrainNewrelicEnabled, s.IsLogdrainNewrelicEnabled)
	setStringPtr(f.LogdrainNewrelicBaseURI, s.LogdrainNewrelicBaseURI)
	setStringPtr(f.LogdrainNewrelicLicenseKey, s.LogdrainNewrelicLicenseKey)
	setStringPtr(f.ComposeVersion, s.ComposeVersion)
	setStringPtr(f.ComposeVersionCheckedAt, s.ComposeVersionCheckedAt)
	setStringPtr(f.DockerVersion, s.DockerVersion)
	setStringPtr(f.DockerVersionCheckedAt, s.DockerVersionCheckedAt)
	setIntPtr(f.BackupCompressionCPUPercentage, s.BackupCompressionCPUPercentage)
	if keepCPU && f.BackupCompressionCPUPercentage != nil {
		*f.BackupCompressionCPUPercentage = priorCPU
	}
}

func configuredString(withhold bool, v *types.String) (types.String, bool) {
	if !withhold || v == nil || v.IsNull() || v.IsUnknown() {
		return types.StringNull(), false
	}
	return *v, true
}

func configuredInt(withhold bool, v *types.Int64) (types.Int64, bool) {
	if !withhold || v == nil || v.IsNull() || v.IsUnknown() {
		return types.Int64Null(), false
	}
	return *v, true
}

func flattenDiskInterval(api *int, dst *types.Int64) {
	if dst == nil {
		return
	}
	if api != nil {
		*dst = types.Int64Value(int64(*api))
		return
	}
	if dst.IsUnknown() || dst.IsNull() {
		*dst = types.Int64Null()
	}
}

func setBoolPtr(dst *types.Bool, v bool) {
	if dst == nil {
		return
	}
	*dst = types.BoolValue(v)
}

func setBoolPtrOptional(dst *types.Bool, v *bool) {
	if dst == nil {
		return
	}
	if v == nil {
		*dst = types.BoolNull()
		return
	}
	*dst = types.BoolValue(*v)
}

func setStringPtr(dst *types.String, v string) {
	if dst == nil {
		return
	}
	*dst = flex.StringToFramework(v)
}

func setNullableString(dst *types.String, api *string) {
	if dst == nil {
		return
	}
	if api != nil && *api != "" {
		*dst = types.StringValue(*api)
		return
	}
	*dst = types.StringNull()
}

func setIntPtr(dst *types.Int64, v *int) {
	if dst == nil {
		return
	}
	if v == nil {
		*dst = types.Int64Null()
		return
	}
	*dst = types.Int64Value(int64(*v))
}

// HasNonDefaultSettings returns true if any settings field in the plan
// differs from Coolify's create-time default. Used by Create methods to
// decide whether a post-create PATCH is needed for settings.
func HasNonDefaultSettings(p ServerCommonPtrs) bool {
	return flex.Int64ValueNonDefault(*p.ConcurrentBuilds, 2) ||
		flex.Int64ValueNonDefault(*p.DynamicTimeout, 3600) ||
		flex.Int64ValueNonDefault(*p.DeploymentQueueLimit, 25) ||
		flex.Int64ValueNonDefault(*p.ConnectionTimeout, 10) ||
		flex.Int64ValueNonDefault(*p.ServerDiskUsageNotificationThreshold, 80) ||
		flex.StringValueNonDefault(*p.ServerDiskUsageCheckFrequency, "") ||
		flex.BoolPtrNonDefault(p.IsTerminalEnabled, true) ||
		diskIntervalConfigured(p) ||
		stringConfigured(p.WildcardDomain) ||
		stringConfigured(p.ServerTimezone) ||
		intConfigured(p.BackupCompressionCPUPercentage) ||
		stringConfigured(p.PublicIPv4) ||
		stringConfigured(p.PublicIPv6)
}

func stringConfigured(v *types.String) bool {
	return v != nil && !v.IsNull() && !v.IsUnknown() && v.ValueString() != ""
}

func intConfigured(v *types.Int64) bool {
	return v != nil && !v.IsNull() && !v.IsUnknown()
}

// BuildPostCreateSettingsInput returns an UpdateServerInput populated with
// only the settings fields that differ from Coolify's create-time defaults.
// Callers can extend the returned input with additional fields before sending.
func BuildPostCreateSettingsInput(p ServerCommonPtrs) client.UpdateServerInput {
	input := client.UpdateServerInput{
		ConcurrentBuilds:                         flex.IntIfNonDefault(*p.ConcurrentBuilds, 2),
		DynamicTimeout:                           flex.IntIfNonDefault(*p.DynamicTimeout, 3600),
		DeploymentQueueLimit:                     flex.IntIfNonDefault(*p.DeploymentQueueLimit, 25),
		ConnectionTimeout:                        flex.IntIfNonDefault(*p.ConnectionTimeout, 10),
		ServerDiskUsageNotificationThreshold:     flex.IntIfNonDefault(*p.ServerDiskUsageNotificationThreshold, 80),
		ServerDiskUsageCheckFrequency:            flex.StringValueOrNull(*p.ServerDiskUsageCheckFrequency),
		ServerDiskUsageNotificationIntervalHours: diskIntervalPtr(p),
	}
	if p.IsTerminalEnabled != nil {
		input.IsTerminalEnabled = flex.BoolIfNonDefault(*p.IsTerminalEnabled, true)
	}
	if stringConfigured(p.WildcardDomain) {
		v := p.WildcardDomain.ValueString()
		input.WildcardDomain = &v
	}
	if stringConfigured(p.ServerTimezone) {
		v := p.ServerTimezone.ValueString()
		input.ServerTimezone = &v
	}
	if intConfigured(p.BackupCompressionCPUPercentage) {
		v := int(p.BackupCompressionCPUPercentage.ValueInt64())
		input.BackupCompressionCPUPercentage = &v
	}
	if stringConfigured(p.PublicIPv4) {
		input.PublicIPv4 = client.NewJSONString(p.PublicIPv4.ValueString())
	}
	if stringConfigured(p.PublicIPv6) {
		input.PublicIPv6 = client.NewJSONString(p.PublicIPv6.ValueString())
	}
	return input
}

// HasNonDefaultCloudProviderSettings reports whether a cloud-provisioned
// server (Hetzner/DigitalOcean/Vultr) needs a post-create PATCH. Cloud create
// endpoints only accept provider-specific fields, so description/port/user/
// is_build_server and extended settings must be applied afterward when non-default.
func HasNonDefaultCloudProviderSettings(p ServerCommonPtrs) bool {
	descriptionSetEmpty := p.Description != nil && !p.Description.IsNull() && !p.Description.IsUnknown() && p.Description.ValueString() == ""
	return descriptionSetEmpty ||
		flex.StringValueNonDefault(*p.Description, "") ||
		flex.Int64ValueNonDefault(*p.Port, 22) ||
		flex.StringValueNonDefault(*p.User, "root") ||
		flex.BoolValueNonDefault(*p.IsBuildServer, false) ||
		(p.ServerRole != nil && flex.StringValueNonDefault(*p.ServerRole, "")) ||
		HasNonDefaultSettings(p)
}

// BuildPostCreateCloudProviderInput builds the follow-up PATCH body for
// Hetzner, DigitalOcean, Vultr, and Hostinger servers after provider-specific create.
func BuildPostCreateCloudProviderInput(p ServerCommonPtrs) client.UpdateServerInput {
	input := BuildPostCreateSettingsInput(p)
	// Core fields the cloud create endpoints do not accept.
	input.Description = flex.StringValueOrNull(*p.Description)
	input.Port = flex.IntIfNonDefault(*p.Port, 22)
	input.User = flex.StringValueOrNull(*p.User)
	input.IsBuildServer = flex.BoolValueOrNull(*p.IsBuildServer)
	if p.ServerRole != nil {
		input.ServerRole = flex.StringValueOrNull(*p.ServerRole)
	}
	return input
}

// NormalizeUnknownCloudServerPlanFields resolves Optional+Computed fields
// that remain unknown after create so partial state is valid before
// read-back (cloud providers often leave IP/reachability unknown at create).
func NormalizeUnknownCloudServerPlanFields(p ServerCommonPtrs) {
	if p.Description != nil && p.Description.IsUnknown() {
		*p.Description = types.StringNull()
	}
	if p.IP != nil && p.IP.IsUnknown() {
		*p.IP = types.StringNull()
	}
	if p.IsReachable != nil && p.IsReachable.IsUnknown() {
		*p.IsReachable = types.BoolNull()
	}
	if p.IsUsable != nil && p.IsUsable.IsUnknown() {
		*p.IsUsable = types.BoolNull()
	}
	if p.ServerDiskUsageCheckFrequency != nil && p.ServerDiskUsageCheckFrequency.IsUnknown() {
		*p.ServerDiskUsageCheckFrequency = types.StringNull()
	}
	if p.ServerDiskUsageNotificationIntervalHours != nil && p.ServerDiskUsageNotificationIntervalHours.IsUnknown() {
		*p.ServerDiskUsageNotificationIntervalHours = types.Int64Null()
	}
}

// NullUnknownServerCreateFields makes every shared server attribute known.
// A failed post-create settings update returns before read-back, and
// Terraform rejects an apply whose new state still has unknown values.
func NullUnknownServerCreateFields(p ServerCommonPtrs) {
	flex.NormalizeUnknownString(p.UUID)
	flex.NormalizeUnknownString(p.Name)
	flex.NormalizeUnknownString(p.Description)
	flex.NormalizeUnknownString(p.IP)
	flex.NormalizeUnknownString(p.User)
	flex.NormalizeUnknownString(p.PrivateKeyUUID)
	flex.NormalizeUnknownString(p.ServerRole)
	flex.NormalizeUnknownString(p.ServerDiskUsageCheckFrequency)
	flex.NormalizeUnknownString(p.WildcardDomain)
	flex.NormalizeUnknownString(p.ServerTimezone)
	flex.NormalizeUnknownString(p.SentinelToken)
	flex.NormalizeUnknownString(p.SentinelCustomURL)
	flex.NormalizeUnknownString(p.LogdrainAxiomAPIKey)
	flex.NormalizeUnknownString(p.LogdrainAxiomDatasetName)
	flex.NormalizeUnknownString(p.LogdrainCustomConfig)
	flex.NormalizeUnknownString(p.LogdrainCustomConfigParser)
	flex.NormalizeUnknownString(p.LogdrainHighlightProjectID)
	flex.NormalizeUnknownString(p.LogdrainNewrelicBaseURI)
	flex.NormalizeUnknownString(p.LogdrainNewrelicLicenseKey)
	flex.NormalizeUnknownString(p.ComposeVersion)
	flex.NormalizeUnknownString(p.ComposeVersionCheckedAt)
	flex.NormalizeUnknownString(p.DockerVersion)
	flex.NormalizeUnknownString(p.DockerVersionCheckedAt)
	flex.NormalizeUnknownString(p.PublicIPv4)
	flex.NormalizeUnknownString(p.PublicIPv6)
	flex.NormalizeUnknownInt64(p.Port)
	flex.NormalizeUnknownInt64(p.ConcurrentBuilds)
	flex.NormalizeUnknownInt64(p.DynamicTimeout)
	flex.NormalizeUnknownInt64(p.DeploymentQueueLimit)
	flex.NormalizeUnknownInt64(p.ConnectionTimeout)
	flex.NormalizeUnknownInt64(p.ServerDiskUsageNotificationThreshold)
	flex.NormalizeUnknownInt64(p.ServerDiskUsageNotificationIntervalHours)
	flex.NormalizeUnknownInt64(p.SentinelMetricsHistoryDays)
	flex.NormalizeUnknownInt64(p.SentinelMetricsRefreshRateSeconds)
	flex.NormalizeUnknownInt64(p.SentinelPushIntervalSeconds)
	flex.NormalizeUnknownString(p.DockerCleanupFrequency)
	flex.NormalizeUnknownInt64(p.DockerCleanupThreshold)
	flex.NormalizeUnknownInt64(p.BackupCompressionCPUPercentage)
	flex.NormalizeUnknownBool(p.IsBuildServer)
	flex.NormalizeUnknownBool(p.IsReachable)
	flex.NormalizeUnknownBool(p.IsUsable)
	flex.NormalizeUnknownBool(p.InstantValidate)
	flex.NormalizeUnknownBool(p.IsCloudFlareTunnel)
	flex.NormalizeUnknownBool(p.IsMetricsEnabled)
	flex.NormalizeUnknownBool(p.IsTerminalEnabled)
	flex.NormalizeUnknownBool(p.IsSentinelEnabled)
	flex.NormalizeUnknownBool(p.ForceDockerCleanup)
	flex.NormalizeUnknownBool(p.DeleteUnusedVolumes)
	flex.NormalizeUnknownBool(p.DeleteUnusedNetworks)
	flex.NormalizeUnknownBool(p.GenerateExactLabels)
	flex.NormalizeUnknownBool(p.ForceDisabled)
	flex.NormalizeUnknownBool(p.IsJumpServer)
	flex.NormalizeUnknownBool(p.IsSwarmManager)
	flex.NormalizeUnknownBool(p.IsSwarmWorker)
	flex.NormalizeUnknownBool(p.IsSentinelDebugEnabled)
	flex.NormalizeUnknownBool(p.DisableApplicationImageRetention)
	flex.NormalizeUnknownBool(p.IsLogdrainAxiomEnabled)
	flex.NormalizeUnknownBool(p.IsLogdrainCustomEnabled)
	flex.NormalizeUnknownBool(p.IsLogdrainHighlightEnabled)
	flex.NormalizeUnknownBool(p.IsLogdrainNewrelicEnabled)
}

// ApplyPostCreateCloudProviderSettings sends the shared post-create PATCH
// when HasNonDefaultCloudProviderSettings is true. No-op when all defaults.
func ApplyPostCreateCloudProviderSettings(ctx context.Context, c *client.Client, uuid string, p ServerCommonPtrs, diags *diag.Diagnostics) error {
	if p.ServerDiskUsageNotificationIntervalHours != nil {
		WarnDiskUsageInterval(c, *p.ServerDiskUsageNotificationIntervalHours, diags)
	}
	if err := RejectUnsupportedServerPublicIPs(c, p); err != nil {
		return fmt.Errorf("server %s: %w", uuid, err)
	}
	if err := RejectLocalhostServerPublicIPs(ctx, c, uuid, planIP(p), p, NullPublicIPState(p)); err != nil {
		return fmt.Errorf("server %s: %w", uuid, err)
	}
	WarnUnsupportedServerV451(c, p, diags)
	if !HasNonDefaultCloudProviderSettings(p) {
		return nil
	}
	input := BuildPostCreateCloudProviderInput(p)
	omitDefaultServerRoleWrite(c, &input)
	if _, err := c.UpdateServer(ctx, uuid, input); err != nil {
		return fmt.Errorf("server %s: %w", uuid, err)
	}
	return nil
}

// omitDefaultServerRoleWrite drops a default is_build_server=false when this
// Coolify maps that false to server_role=both. SupportsServerRole is true for
// a 4.3.0 version string, and that allow-list rejects server_role. An explicit
// role or a true build flag is unchanged. Matches serverResource.Create.
func omitDefaultServerRoleWrite(c *client.Client, input *client.UpdateServerInput) {
	if input == nil || c == nil || !c.SupportsServerRole() {
		return
	}
	if input.ServerRole != nil && strings.TrimSpace(*input.ServerRole) != "" {
		return
	}
	if input.IsBuildServer != nil && !*input.IsBuildServer {
		input.IsBuildServer = nil
	}
}

func diskIntervalConfigured(p ServerCommonPtrs) bool {
	return p.ServerDiskUsageNotificationIntervalHours != nil &&
		flex.Int64PtrConfigured(p.ServerDiskUsageNotificationIntervalHours)
}

func diskIntervalPtr(p ServerCommonPtrs) *int {
	if !diskIntervalConfigured(p) {
		return nil
	}
	v := int(p.ServerDiskUsageNotificationIntervalHours.ValueInt64())
	return &v
}

func diskIntervalIfChanged(plan, state ServerCommonPtrs) *int {
	if plan.ServerDiskUsageNotificationIntervalHours == nil || state.ServerDiskUsageNotificationIntervalHours == nil {
		return nil
	}
	return flex.IntIfChanged(*plan.ServerDiskUsageNotificationIntervalHours, *state.ServerDiskUsageNotificationIntervalHours)
}

// WarnDiskUsageInterval tells the user when a configured interval will not
// be sent because the connected Coolify is older than 4.4 tip.
func WarnDiskUsageInterval(c *client.Client, v types.Int64, diags *diag.Diagnostics) {
	if c == nil || c.SupportsCoolify44Tip() || v.IsNull() || v.IsUnknown() || diags == nil {
		return
	}
	diags.AddWarning(
		"Disk usage notification interval was not sent",
		fmt.Sprintf("server_disk_usage_notification_interval_hours stays in state and is not sent to Coolify %s. The field requires Coolify 4.4 or later (not v4.4-rc.1).", c.CoolifyVersion),
	)
}

// AlignUnconfiguredServerRole sets the planned server_role from
// is_build_server when the user left server_role unset and the build
// flag is changing (or this is create, so there is no prior flag).
// Coolify >= 4.4 persists server_role. An unchanged false flag must
// not replace a deployment or build role copied from state.
func AlignUnconfiguredServerRole(c *client.Client, configRole, planRole *types.String, planBuild, stateBuild *types.Bool) {
	if c == nil || c.CoolifyVersion == "" || !c.SupportsServerRole() {
		return
	}
	if configRole == nil || planRole == nil || planBuild == nil {
		return
	}
	if !configRole.IsNull() && !configRole.IsUnknown() {
		return
	}
	if planBuild.IsNull() || planBuild.IsUnknown() {
		return
	}
	if stateBuild == nil || stateBuild.IsNull() || stateBuild.IsUnknown() {
		// Create. False is the schema default. Sending server_role=both
		// 422s on instances whose version string looks like 4.4 tip but
		// whose allow-list does not include the key (CI edge "4.3.0").
		if planBuild.ValueBool() {
			*planRole = types.StringValue("build")
		}
		return
	}
	if stateBuild.ValueBool() == planBuild.ValueBool() {
		return
	}
	if planBuild.ValueBool() {
		*planRole = types.StringValue("build")
		return
	}
	*planRole = types.StringValue("both")
}

// BuildServerUpdateInput constructs an UpdateServerInput from the diff
// between plan and state for the shared server fields.
func BuildServerUpdateInput(plan, state ServerCommonPtrs) client.UpdateServerInput {
	input := client.UpdateServerInput{
		Name:                                     flex.StringIfChanged(*plan.Name, *state.Name),
		Description:                              flex.StringIfChanged(*plan.Description, *state.Description),
		IP:                                       flex.StringIfChanged(*plan.IP, *state.IP),
		Port:                                     flex.IntIfChanged(*plan.Port, *state.Port),
		User:                                     flex.StringIfChanged(*plan.User, *state.User),
		PrivateKeyUUID:                           flex.StringIfChanged(*plan.PrivateKeyUUID, *state.PrivateKeyUUID),
		IsBuildServer:                            flex.BoolIfChanged(*plan.IsBuildServer, *state.IsBuildServer),
		ConcurrentBuilds:                         flex.IntIfChanged(*plan.ConcurrentBuilds, *state.ConcurrentBuilds),
		DynamicTimeout:                           flex.IntIfChanged(*plan.DynamicTimeout, *state.DynamicTimeout),
		DeploymentQueueLimit:                     flex.IntIfChanged(*plan.DeploymentQueueLimit, *state.DeploymentQueueLimit),
		ConnectionTimeout:                        flex.IntIfChanged(*plan.ConnectionTimeout, *state.ConnectionTimeout),
		ServerDiskUsageNotificationThreshold:     flex.IntIfChanged(*plan.ServerDiskUsageNotificationThreshold, *state.ServerDiskUsageNotificationThreshold),
		ServerDiskUsageCheckFrequency:            flex.StringIfChanged(*plan.ServerDiskUsageCheckFrequency, *state.ServerDiskUsageCheckFrequency),
		ServerDiskUsageNotificationIntervalHours: diskIntervalIfChanged(plan, state),
	}
	if plan.IsTerminalEnabled != nil && state.IsTerminalEnabled != nil {
		input.IsTerminalEnabled = flex.BoolIfChanged(*plan.IsTerminalEnabled, *state.IsTerminalEnabled)
	}
	if plan.ServerRole != nil && state.ServerRole != nil {
		input.ServerRole = flex.StringIfChanged(*plan.ServerRole, *state.ServerRole)
	}
	if plan.InstantValidate != nil && state.InstantValidate != nil {
		input.InstantValidate = flex.BoolIfChanged(*plan.InstantValidate, *state.InstantValidate)
	}
	if plan.WildcardDomain != nil && state.WildcardDomain != nil {
		input.WildcardDomain = flex.StringIfChanged(*plan.WildcardDomain, *state.WildcardDomain)
	}
	if plan.ServerTimezone != nil && state.ServerTimezone != nil {
		input.ServerTimezone = flex.StringIfChanged(*plan.ServerTimezone, *state.ServerTimezone)
	}
	if plan.BackupCompressionCPUPercentage != nil && state.BackupCompressionCPUPercentage != nil {
		input.BackupCompressionCPUPercentage = flex.IntIfChanged(*plan.BackupCompressionCPUPercentage, *state.BackupCompressionCPUPercentage)
	}
	input.PublicIPv4 = publicIPIfChanged(plan.PublicIPv4, state.PublicIPv4)
	input.PublicIPv6 = publicIPIfChanged(plan.PublicIPv6, state.PublicIPv6)
	return input
}

// publicIPIfChanged omits an unchanged address. A null plan with a stored
// address sends JSON null, which is what Coolify requires to clear it.
func publicIPIfChanged(plan, state *types.String) *client.JSONString {
	if plan == nil || state == nil || plan.IsUnknown() || plan.Equal(*state) {
		return nil
	}
	if plan.IsNull() {
		if state.IsNull() || state.IsUnknown() || state.ValueString() == "" {
			return nil
		}
		return client.NewJSONNull()
	}
	return client.NewJSONString(canonicalPublicIP(plan.ValueString()))
}

// RejectUnsupportedServerPublicIPs reports when public_ipv4 or public_ipv6
// is set and this Coolify would reject the keys.
func RejectUnsupportedServerPublicIPs(c *client.Client, p ServerCommonPtrs) error {
	if c == nil || c.SupportsServerPublicIPs() {
		return nil
	}
	if !stringConfigured(p.PublicIPv4) && !stringConfigured(p.PublicIPv6) {
		return nil
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	return fmt.Errorf("this Coolify instance (%s) does not accept public_ipv4 or public_ipv6 (added in Coolify v4.7.7). Upgrade Coolify, or remove public_ipv4 and public_ipv6", ver)
}

const localhostServerIP = "host.docker.internal"

// RejectLocalhostServerPublicIPs fails the apply when a public address is
// set on a server Coolify treats as localhost. Coolify skips the write and
// still returns success, so a later read would store null.
func RejectLocalhostServerPublicIPs(ctx context.Context, c *client.Client, uuid, planIP string, plan, state ServerCommonPtrs) error {
	setting := stringConfigured(plan.PublicIPv4) || stringConfigured(plan.PublicIPv6)
	clearing := publicIPClears(plan, state)
	if !setting && !clearing {
		return nil
	}
	if planIP == localhostServerIP && setting {
		return errLocalhostPublicIP
	}
	if c == nil || uuid == "" {
		return nil
	}
	srv, err := c.GetServer(ctx, uuid)
	if err != nil {
		return fmt.Errorf("checking whether server %s is localhost: %w", uuid, err)
	}
	if srv != nil && serverIsLocalhost(srv) {
		return errLocalhostPublicIP
	}
	return nil
}

func publicIPClears(plan, state ServerCommonPtrs) bool {
	return jsonNull(publicIPIfChanged(plan.PublicIPv4, state.PublicIPv4)) ||
		jsonNull(publicIPIfChanged(plan.PublicIPv6, state.PublicIPv6))
}

func jsonNull(v *client.JSONString) bool {
	return v != nil && v.Null
}

// SendServerUpdate patches public-IP clears before an IP change to
// host.docker.internal. Coolify applies ip first and then ignores
// public_ipv4 and public_ipv6 once the server is localhost.
func SendServerUpdate(ctx context.Context, c *client.Client, uuid string, plan ServerCommonPtrs, input client.UpdateServerInput) error {
	if planIP(plan) == localhostServerIP && (jsonNull(input.PublicIPv4) || jsonNull(input.PublicIPv6)) {
		clear := client.UpdateServerInput{PublicIPv4: input.PublicIPv4, PublicIPv6: input.PublicIPv6}
		if _, err := c.UpdateServer(ctx, uuid, clear); err != nil {
			return err
		}
		input.PublicIPv4 = nil
		input.PublicIPv6 = nil
	}
	_, err := c.UpdateServer(ctx, uuid, input)
	return err
}

func NullPublicIPState(plan ServerCommonPtrs) ServerCommonPtrs {
	state := plan
	v4 := types.StringNull()
	v6 := types.StringNull()
	state.PublicIPv4 = &v4
	state.PublicIPv6 = &v6
	return state
}

func planIP(p ServerCommonPtrs) string {
	if p.IP == nil || p.IP.IsNull() || p.IP.IsUnknown() {
		return ""
	}
	return p.IP.ValueString()
}

func serverIsLocalhost(srv *client.Server) bool {
	if srv.IP == localhostServerIP {
		return true
	}
	return srv.IsCoolifyHost != nil && *srv.IsCoolifyHost
}

var errLocalhostPublicIP = fmt.Errorf("public_ipv4 and public_ipv6 are ignored on localhost (host.docker.internal or the Coolify host) and Coolify still returns success; remove public_ipv4 and public_ipv6")

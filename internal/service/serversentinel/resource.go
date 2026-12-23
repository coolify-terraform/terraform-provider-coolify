package serversentinel

import (
	"context"
	"fmt"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*res)(nil)
	_ resource.ResourceWithConfigure   = (*res)(nil)
	_ resource.ResourceWithImportState = (*res)(nil)
)

type res struct{ client *client.Client }

type model struct {
	ServerUUID                        types.String `tfsdk:"server_uuid"`
	IsSentinelEnabled                 types.Bool   `tfsdk:"is_sentinel_enabled"`
	IsMetricsEnabled                  types.Bool   `tfsdk:"is_metrics_enabled"`
	IsSentinelDebugEnabled            types.Bool   `tfsdk:"is_sentinel_debug_enabled"`
	SentinelToken                     types.String `tfsdk:"sentinel_token"`
	SentinelMetricsRefreshRateSeconds types.Int64  `tfsdk:"sentinel_metrics_refresh_rate_seconds"`
	SentinelMetricsHistoryDays        types.Int64  `tfsdk:"sentinel_metrics_history_days"`
	SentinelPushIntervalSeconds       types.Int64  `tfsdk:"sentinel_push_interval_seconds"`
	SentinelCustomURL                 types.String `tfsdk:"sentinel_custom_url"`
	TrafficTopN                       types.Int64  `tfsdk:"traffic_topn"`
	TrafficSampleThreshold            types.Int64  `tfsdk:"traffic_sample_threshold"`
	TrafficRetention1hDays            types.Int64  `tfsdk:"traffic_retention_1h_days"`
	TrafficRetention1dDays            types.Int64  `tfsdk:"traffic_retention_1d_days"`
	IsGeoIPEnabled                    types.Bool   `tfsdk:"is_geoip_enabled"`
	GeoIPRefreshDays                  types.Int64  `tfsdk:"geoip_refresh_days"`
	GeoIPMaxMindLicenseKey            types.String `tfsdk:"geoip_maxmind_license_key"`
	TrafficIPMode                     types.String `tfsdk:"traffic_ip_mode"`
	IsBuildServerSentinelEnabled      types.Bool   `tfsdk:"is_build_server_sentinel_enabled"`
	IsSentinelPullEnabled             types.Bool   `tfsdk:"is_sentinel_pull_enabled"`
	IsContainerLogArchiveEnabled      types.Bool   `tfsdk:"is_container_log_archive_enabled"`
	LogArchiveMaxFileMB               types.Int64  `tfsdk:"log_archive_max_file_mb"`
	LogArchiveMaxTotalMB              types.Int64  `tfsdk:"log_archive_max_total_mb"`
	LogArchiveRetentionDays           types.Int64  `tfsdk:"log_archive_retention_days"`
}

func NewResource() resource.Resource { return &res{} }

func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_sentinel"
}

func (r *res) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Coolify Sentinel (host metrics agent) settings for a server. Requires Coolify >= v4.3.0 (GET/PATCH `/servers/{uuid}/sentinel`). Pull mode and container log archive require Coolify >= v4.8.0. `is_build_server_sentinel_enabled` is on Coolify next after 2026-12-22 and is not in tag v4.8.0-rc.2. Destroy tries to set is_sentinel_enabled to false; newer Coolify extra-key 422s that field (Sentinel is mandatory on regular servers) and destroy then only drops state. An omitted setting keeps the last applied value and does not show as known after apply.",
		Attributes:          sentinelAttributes(),
	}
}

func sentinelAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"server_uuid": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{validate.UUID()}},
		"is_sentinel_enabled": schema.BoolAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Whether Sentinel is enabled. Coolify tip after 2026-09-15 " +
				"treats Sentinel as mandatory on regular servers, so PATCH extra-key 422s " +
				"this field (GET remains). Writable on Coolify 4.3.x before that change. " +
				"An omitted value keeps the last applied value.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_metrics_enabled": schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_sentinel_debug_enabled": schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"sentinel_token": schema.StringAttribute{
			Optional:            true,
			Sensitive:           true,
			MarkdownDescription: "Sentinel agent token. Preserved on refresh when GET omits it. After import, keep the token in configuration; GET typically hides it so import cannot seed state.",
		},
		"sentinel_metrics_refresh_rate_seconds": schema.Int64Attribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"sentinel_metrics_history_days": schema.Int64Attribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"sentinel_push_interval_seconds": schema.Int64Attribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"sentinel_custom_url": schema.StringAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Custom Sentinel push URL. Writable on GET/PATCH `/servers/{uuid}/sentinel` " +
				"(unlike the read-only copy on `coolify_server`). Max 255 characters. " +
				"Seeded from GET when Coolify returns a non-empty value; keep it in configuration " +
				"after import if GET still omits it.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"traffic_topn": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "How many top talkers Sentinel stores for traffic analytics. Coolify default is `50`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.AtLeast(1)},
		},
		"traffic_sample_threshold": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Minimum bytes before a flow is sampled. Coolify default is `0`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.AtLeast(0)},
		},
		"traffic_retention_1h_days": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Days to retain 1-hour traffic buckets. Coolify default is `30`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.AtLeast(1)},
		},
		"traffic_retention_1d_days": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Days to retain 1-day traffic buckets. Coolify default is `395`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.AtLeast(1)},
		},
		"is_geoip_enabled": schema.BoolAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Whether GeoIP lookup is enabled for Sentinel traffic. Coolify default is `true`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"geoip_refresh_days": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "How often Sentinel refreshes the GeoIP database, in days. Coolify default is `30`. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.AtLeast(1)},
		},
		"geoip_maxmind_license_key": schema.StringAttribute{
			Optional:  true,
			Sensitive: true,
			MarkdownDescription: "MaxMind license key for GeoIP database downloads. Preserved on refresh when GET omits it. " +
				"Requires Coolify >= 4.4 (not in tag v4.3.23 or v4.4-rc.1). Against older instances the provider omits it on write. " +
				"After import, keep the key in configuration; GET typically hides it unless the token has read:sensitive.",
		},
		"traffic_ip_mode":                  trafficIPModeAttribute(),
		"is_build_server_sentinel_enabled": buildServerSentinelAttribute(),
		"is_sentinel_pull_enabled": schema.BoolAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Coolify reads Sentinel reports over SSH instead of Sentinel pushing them. " +
				"Use it when the server cannot reach Coolify. Coolify's stored default is false. Changing it restarts Sentinel. " +
				"Requires Coolify >= v4.8.0. Setting this on an older instance fails the apply.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"is_container_log_archive_enabled": schema.BoolAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Keep logs of Coolify-managed containers after the container is removed. " +
				"Coolify's stored default is true. Size and retention limits need Sentinel 1.1.8 or later. Changing it restarts Sentinel. " +
				"Requires Coolify >= v4.8.0. Setting this on an older instance fails the apply.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"log_archive_max_file_mb": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Size in MB at which one archive file is rotated. One rotated file is kept. Integer from 1 to 1024. " +
				"Coolify's stored default is 10. Requires Coolify >= v4.8.0.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(1, 1024)},
		},
		"log_archive_max_total_mb": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Total archive size in MB. Sentinel deletes the oldest files above it. Integer from 1 to 102400. " +
				"Coolify's stored default is 1024. Requires Coolify >= v4.8.0.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(1, 102400)},
		},
		"log_archive_retention_days": schema.Int64Attribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Sentinel deletes archive files that were not written for this many days. Integer from 1 to 365. " +
				"Coolify's stored default is 7. Requires Coolify >= v4.8.0.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(1, 365)},
		},
	}
}

func buildServerSentinelAttribute() schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional: true,
		Computed: true,
		MarkdownDescription: "Run Sentinel on this server while its role is build. Coolify's stored default is false. " +
			"When this is true, a build server starts Sentinel and can collect metrics. " +
			"When it is false, changing the server role to build turns Sentinel and metrics off. " +
			"The key is on Coolify next after 2026-12-22 (coollabsio/coolify#13013). " +
			"It is not in tag v4.8.0-rc.2 or on main. Preview images still report 4.8.0-rc.2, " +
			"so the provider sends the key when the reported version is at least v4.8.0 and this attribute is set. " +
			"Tag v4.8.0-rc.2 then returns an extra-key 422. Setting it before v4.8.0 fails the apply before the request.",
		PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func trafficIPModeAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Optional: true,
		Computed: true,
		MarkdownDescription: "How Sentinel stores client IPs for the Top IPs breakdown. " +
			"`full` keeps the visitor IP, `anonymized` stores /24 and /48 networks, " +
			"`off` drops the IP dimension. On create, leaving it unset lets Coolify use `full`. Removing the attribute later does not clear a stored value; set `full` to restore that default. " +
			"Requires Coolify >= v4.4.2. v4.4.0, v4.4.1, and v4.4-rc.1 reject the key. " +
			"Import on those versions leaves the attribute unset.",
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:    []validator.String{stringvalidator.OneOf("full", "anonymized", "off")},
	}
}

func (r *res) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func toInput(m model) client.ServerSentinel {
	in := client.ServerSentinel{
		IsSentinelEnabled:      flex.BoolValueOrNull(m.IsSentinelEnabled),
		IsMetricsEnabled:       flex.BoolValueOrNull(m.IsMetricsEnabled),
		IsSentinelDebugEnabled: flex.BoolValueOrNull(m.IsSentinelDebugEnabled),
		SentinelToken:          m.SentinelToken.ValueString(),
		SentinelCustomURL:      m.SentinelCustomURL.ValueString(),
	}
	if !m.SentinelMetricsRefreshRateSeconds.IsNull() && !m.SentinelMetricsRefreshRateSeconds.IsUnknown() {
		v := m.SentinelMetricsRefreshRateSeconds.ValueInt64()
		in.SentinelMetricsRefreshRateSeconds = &v
	}
	if !m.SentinelMetricsHistoryDays.IsNull() && !m.SentinelMetricsHistoryDays.IsUnknown() {
		v := m.SentinelMetricsHistoryDays.ValueInt64()
		in.SentinelMetricsHistoryDays = &v
	}
	if !m.SentinelPushIntervalSeconds.IsNull() && !m.SentinelPushIntervalSeconds.IsUnknown() {
		v := m.SentinelPushIntervalSeconds.ValueInt64()
		in.SentinelPushIntervalSeconds = &v
	}
	if !m.TrafficTopN.IsNull() && !m.TrafficTopN.IsUnknown() {
		v := m.TrafficTopN.ValueInt64()
		in.TrafficTopN = &v
	}
	if !m.TrafficSampleThreshold.IsNull() && !m.TrafficSampleThreshold.IsUnknown() {
		v := m.TrafficSampleThreshold.ValueInt64()
		in.TrafficSampleThreshold = &v
	}
	if !m.TrafficRetention1hDays.IsNull() && !m.TrafficRetention1hDays.IsUnknown() {
		v := m.TrafficRetention1hDays.ValueInt64()
		in.TrafficRetention1hDays = &v
	}
	if !m.TrafficRetention1dDays.IsNull() && !m.TrafficRetention1dDays.IsUnknown() {
		v := m.TrafficRetention1dDays.ValueInt64()
		in.TrafficRetention1dDays = &v
	}
	in.IsGeoIPEnabled = flex.BoolValueOrNull(m.IsGeoIPEnabled)
	if !m.GeoIPRefreshDays.IsNull() && !m.GeoIPRefreshDays.IsUnknown() {
		v := m.GeoIPRefreshDays.ValueInt64()
		in.GeoIPRefreshDays = &v
	}
	in.GeoIPMaxMindLicenseKey = m.GeoIPMaxMindLicenseKey.ValueString()
	if !m.TrafficIPMode.IsNull() && !m.TrafficIPMode.IsUnknown() && m.TrafficIPMode.ValueString() != "" {
		in.TrafficIPMode = m.TrafficIPMode.ValueString()
	}
	in.IsBuildServerSentinelEnabled = flex.BoolValueOrNull(m.IsBuildServerSentinelEnabled)
	in.IsSentinelPullEnabled = flex.BoolValueOrNull(m.IsSentinelPullEnabled)
	in.IsContainerLogArchiveEnabled = flex.BoolValueOrNull(m.IsContainerLogArchiveEnabled)
	in.LogArchiveMaxFileMB = flex.Int64PtrFromFramework(m.LogArchiveMaxFileMB)
	in.LogArchiveMaxTotalMB = flex.Int64PtrFromFramework(m.LogArchiveMaxTotalMB)
	in.LogArchiveRetentionDays = flex.Int64PtrFromFramework(m.LogArchiveRetentionDays)
	return in
}

func flatten(s *client.ServerSentinel, m *model) {
	if s.IsSentinelEnabled != nil {
		m.IsSentinelEnabled = types.BoolValue(*s.IsSentinelEnabled)
	} else if m.IsSentinelEnabled.IsUnknown() {
		m.IsSentinelEnabled = types.BoolValue(false)
	}
	if s.IsMetricsEnabled != nil {
		m.IsMetricsEnabled = types.BoolValue(*s.IsMetricsEnabled)
	} else if m.IsMetricsEnabled.IsUnknown() {
		m.IsMetricsEnabled = types.BoolValue(false)
	}
	if s.IsSentinelDebugEnabled != nil {
		m.IsSentinelDebugEnabled = types.BoolValue(*s.IsSentinelDebugEnabled)
	} else if m.IsSentinelDebugEnabled.IsUnknown() {
		m.IsSentinelDebugEnabled = types.BoolValue(false)
	}
	if s.SentinelToken != "" && !m.SentinelToken.IsNull() {
		m.SentinelToken = types.StringValue(s.SentinelToken)
	}
	if s.SentinelMetricsRefreshRateSeconds != nil {
		m.SentinelMetricsRefreshRateSeconds = types.Int64Value(*s.SentinelMetricsRefreshRateSeconds)
	} else if m.SentinelMetricsRefreshRateSeconds.IsUnknown() {
		m.SentinelMetricsRefreshRateSeconds = types.Int64Null()
	}
	if s.SentinelMetricsHistoryDays != nil {
		m.SentinelMetricsHistoryDays = types.Int64Value(*s.SentinelMetricsHistoryDays)
	} else if m.SentinelMetricsHistoryDays.IsUnknown() {
		m.SentinelMetricsHistoryDays = types.Int64Null()
	}
	if s.SentinelPushIntervalSeconds != nil {
		m.SentinelPushIntervalSeconds = types.Int64Value(*s.SentinelPushIntervalSeconds)
	} else if m.SentinelPushIntervalSeconds.IsUnknown() {
		m.SentinelPushIntervalSeconds = types.Int64Null()
	}
	if s.SentinelCustomURL != "" {
		m.SentinelCustomURL = types.StringValue(s.SentinelCustomURL)
	} else if m.SentinelCustomURL.IsUnknown() {
		m.SentinelCustomURL = types.StringNull()
	}
	flattenInt64(s.TrafficTopN, &m.TrafficTopN)
	flattenInt64(s.TrafficSampleThreshold, &m.TrafficSampleThreshold)
	flattenInt64(s.TrafficRetention1hDays, &m.TrafficRetention1hDays)
	flattenInt64(s.TrafficRetention1dDays, &m.TrafficRetention1dDays)
	if s.IsGeoIPEnabled != nil {
		m.IsGeoIPEnabled = types.BoolValue(*s.IsGeoIPEnabled)
	} else if m.IsGeoIPEnabled.IsUnknown() {
		m.IsGeoIPEnabled = types.BoolNull()
	}
	flattenInt64(s.GeoIPRefreshDays, &m.GeoIPRefreshDays)
	if s.GeoIPMaxMindLicenseKey != "" && !m.GeoIPMaxMindLicenseKey.IsNull() {
		m.GeoIPMaxMindLicenseKey = types.StringValue(s.GeoIPMaxMindLicenseKey)
	}
	flattenStringKeep(s.TrafficIPMode, &m.TrafficIPMode)
	flattenBoolKeep(s.IsBuildServerSentinelEnabled, &m.IsBuildServerSentinelEnabled)
	flattenBoolKeep(s.IsSentinelPullEnabled, &m.IsSentinelPullEnabled)
	flattenBoolKeep(s.IsContainerLogArchiveEnabled, &m.IsContainerLogArchiveEnabled)
	flattenInt64(s.LogArchiveMaxFileMB, &m.LogArchiveMaxFileMB)
	flattenInt64(s.LogArchiveMaxTotalMB, &m.LogArchiveMaxTotalMB)
	flattenInt64(s.LogArchiveRetentionDays, &m.LogArchiveRetentionDays)
}

func flattenBoolKeep(src *bool, dst *types.Bool) {
	if src != nil {
		*dst = types.BoolValue(*src)
	} else if dst.IsUnknown() {
		*dst = types.BoolNull()
	}
}

func flattenStringKeep(src string, dst *types.String) {
	if src != "" {
		*dst = types.StringValue(src)
	} else if dst.IsUnknown() {
		*dst = types.StringNull()
	}
}

func sentinelCoolify48Configured(plan model) bool {
	return boolConfigured(plan.IsBuildServerSentinelEnabled) ||
		boolConfigured(plan.IsSentinelPullEnabled) ||
		boolConfigured(plan.IsContainerLogArchiveEnabled) ||
		intConfigured(plan.LogArchiveMaxFileMB) ||
		intConfigured(plan.LogArchiveMaxTotalMB) ||
		intConfigured(plan.LogArchiveRetentionDays)
}

func boolConfigured(v types.Bool) bool {
	return !v.IsNull() && !v.IsUnknown()
}

func intConfigured(v types.Int64) bool {
	return !v.IsNull() && !v.IsUnknown()
}

func rejectSentinelCoolify48(c *client.Client, plan model, diags *diag.Diagnostics) bool {
	if diags == nil || !sentinelCoolify48Configured(plan) || (c != nil && c.SupportsCoolify48()) {
		return false
	}
	ver := "unknown"
	if c != nil && c.CoolifyVersion != "" {
		ver = c.CoolifyVersion
	}
	if boolConfigured(plan.IsBuildServerSentinelEnabled) {
		diags.AddError(
			"Coolify version cannot enable Sentinel on a build server",
			fmt.Sprintf("This Coolify instance (%s) does not accept is_build_server_sentinel_enabled. The key is on Coolify next after 2026-12-22 and is not in tag v4.8.0-rc.2. The provider sends it when the reported version is at least v4.8.0.", ver),
		)
		return true
	}
	diags.AddError(
		"Coolify version cannot set Sentinel pull or log archive",
		fmt.Sprintf("This Coolify instance (%s) does not accept is_sentinel_pull_enabled, is_container_log_archive_enabled, or the log_archive_* attributes (added in Coolify v4.8.0). Remove them, or upgrade Coolify.", ver),
	)
	return true
}

func warnUnsupportedTrafficIPMode(c *client.Client, plan model, diags *diag.Diagnostics) {
	if diags == nil || c == nil || c.SupportsTrafficIPMode() {
		return
	}
	if plan.TrafficIPMode.IsNull() || plan.TrafficIPMode.IsUnknown() || plan.TrafficIPMode.ValueString() == "" {
		return
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	diags.AddWarning(
		"Coolify version cannot write traffic_ip_mode",
		fmt.Sprintf(
			"This Coolify instance (%s) does not accept traffic_ip_mode on Sentinel settings (added in Coolify v4.4.2). "+
				"The provider will keep the value in Terraform state but will not send it. "+
				"Upgrade to Coolify v4.4.2 or later, or remove traffic_ip_mode from configuration.",
			ver,
		),
	)
}

func flattenInt64(src *int64, dst *types.Int64) {
	if src != nil {
		*dst = types.Int64Value(*src)
	} else if dst.IsUnknown() {
		*dst = types.Int64Null()
	}
}

func (r *res) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnUnsupportedTrafficIPMode(r.client, plan, &resp.Diagnostics)
	if rejectSentinelCoolify48(r.client, plan, &resp.Diagnostics) {
		return
	}
	got, err := r.client.UpdateServerSentinel(ctx, plan.ServerUUID.ValueString(), toInput(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error applying Sentinel settings", err.Error())
		return
	}
	flatten(got, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *res) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token := state.SentinelToken
	got, err := r.client.GetServerSentinel(ctx, state.ServerUUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Sentinel settings", fmt.Sprintf("%s: %s", state.ServerUUID.ValueString(), err))
		return
	}
	license := state.GeoIPMaxMindLicenseKey
	flatten(got, &state)
	if got.SentinelToken == "" {
		state.SentinelToken = token
	}
	if got.GeoIPMaxMindLicenseKey == "" {
		state.GeoIPMaxMindLicenseKey = license
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *res) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnUnsupportedTrafficIPMode(r.client, plan, &resp.Diagnostics)
	if rejectSentinelCoolify48(r.client, plan, &resp.Diagnostics) {
		return
	}
	got, err := r.client.UpdateServerSentinel(ctx, plan.ServerUUID.ValueString(), toInput(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error updating Sentinel settings", err.Error())
		return
	}
	flatten(got, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *res) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	off := false
	in := client.ServerSentinel{IsSentinelEnabled: &off}
	if _, err := r.client.UpdateServerSentinel(ctx, state.ServerUUID.ValueString(), in); err != nil && !client.IsNotFound(err) {
		// Newer Coolify extra-key 422s the enable flag and GET-computes it.
		// Destroy cannot disable remotely; drop state only.
		if !client.IsSentinelEnabledNotAllowed(err) {
			resp.Diagnostics.AddError("Error disabling Sentinel", err.Error())
		}
	}
}

func (r *res) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if err := validate.ImportUUID(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("server_uuid"), req, resp)
}

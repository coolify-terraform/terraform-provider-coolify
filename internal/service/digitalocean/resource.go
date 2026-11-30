package digitalocean

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/server"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &digitalOceanServerResource{}
	_ resource.ResourceWithConfigure   = &digitalOceanServerResource{}
	_ resource.ResourceWithImportState = &digitalOceanServerResource{}
	_ resource.ResourceWithModifyPlan  = &digitalOceanServerResource{}
)

type digitalOceanServerResource struct {
	client *client.Client
}

type digitalOceanServerResourceModel struct {
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	// Computed after create.
	UUID        types.String `tfsdk:"uuid"`
	IP          types.String `tfsdk:"ip"`
	IsReachable types.Bool   `tfsdk:"is_reachable"`
	IsUsable    types.Bool   `tfsdk:"is_usable"`

	// DigitalOcean create-only fields (RequiresReplace).
	CloudProviderTokenUUID types.String `tfsdk:"cloud_provider_token_uuid"`
	Size                   types.String `tfsdk:"size"`
	Region                 types.String `tfsdk:"region"`
	Image                  types.String `tfsdk:"image"`
	DigitalOceanSSHKeyIDs  types.String `tfsdk:"digitalocean_ssh_key_ids"`
	CloudInitScript        types.String `tfsdk:"cloud_init_script"`
	InstantValidate        types.Bool   `tfsdk:"instant_validate"`
	EnableIPv6             types.Bool   `tfsdk:"enable_ipv6"`
	Monitoring             types.Bool   `tfsdk:"monitoring"`

	// Shared server fields (updatable).
	Name                                     types.String `tfsdk:"name"`
	Description                              types.String `tfsdk:"description"`
	Port                                     types.Int64  `tfsdk:"port"`
	User                                     types.String `tfsdk:"user"`
	PrivateKeyUUID                           types.String `tfsdk:"private_key_uuid"`
	IsBuildServer                            types.Bool   `tfsdk:"is_build_server"`
	ServerRole                               types.String `tfsdk:"server_role"`
	ConcurrentBuilds                         types.Int64  `tfsdk:"concurrent_builds"`
	DynamicTimeout                           types.Int64  `tfsdk:"dynamic_timeout"`
	DeploymentQueueLimit                     types.Int64  `tfsdk:"deployment_queue_limit"`
	ConnectionTimeout                        types.Int64  `tfsdk:"connection_timeout"`
	ServerDiskUsageNotificationThreshold     types.Int64  `tfsdk:"server_disk_usage_notification_threshold"`
	ServerDiskUsageNotificationIntervalHours types.Int64  `tfsdk:"server_disk_usage_notification_interval_hours"`
	ServerDiskUsageCheckFrequency            types.String `tfsdk:"server_disk_usage_check_frequency"`
	// Read-only extended settings returned by GET responses.
	WildcardDomain                    types.String `tfsdk:"wildcard_domain"`
	PublicIPv4                        types.String `tfsdk:"public_ipv4"`
	PublicIPv6                        types.String `tfsdk:"public_ipv6"`
	IsCloudFlareTunnel                types.Bool   `tfsdk:"is_cloudflare_tunnel"`
	ServerTimezone                    types.String `tfsdk:"server_timezone"`
	IsMetricsEnabled                  types.Bool   `tfsdk:"is_metrics_enabled"`
	IsTerminalEnabled                 types.Bool   `tfsdk:"is_terminal_enabled"`
	IsSentinelEnabled                 types.Bool   `tfsdk:"is_sentinel_enabled"`
	SentinelMetricsHistoryDays        types.Int64  `tfsdk:"sentinel_metrics_history_days"`
	SentinelMetricsRefreshRateSeconds types.Int64  `tfsdk:"sentinel_metrics_refresh_rate_seconds"`
	SentinelPushIntervalSeconds       types.Int64  `tfsdk:"sentinel_push_interval_seconds"`
	DockerCleanupFrequency            types.String `tfsdk:"docker_cleanup_frequency"`
	DockerCleanupThreshold            types.Int64  `tfsdk:"docker_cleanup_threshold"`
	ForceDockerCleanup                types.Bool   `tfsdk:"force_docker_cleanup"`
	DeleteUnusedVolumes               types.Bool   `tfsdk:"delete_unused_volumes"`
	DeleteUnusedNetworks              types.Bool   `tfsdk:"delete_unused_networks"`
	GenerateExactLabels               types.Bool   `tfsdk:"generate_exact_labels"`
	ForceDisabled                     types.Bool   `tfsdk:"force_disabled"`
	IsJumpServer                      types.Bool   `tfsdk:"is_jump_server"`
	IsSwarmManager                    types.Bool   `tfsdk:"is_swarm_manager"`
	IsSwarmWorker                     types.Bool   `tfsdk:"is_swarm_worker"`
	IsSentinelDebugEnabled            types.Bool   `tfsdk:"is_sentinel_debug_enabled"`
	DisableApplicationImageRetention  types.Bool   `tfsdk:"disable_application_image_retention"`
	SentinelToken                     types.String `tfsdk:"sentinel_token"`
	SentinelCustomURL                 types.String `tfsdk:"sentinel_custom_url"`
	IsLogdrainAxiomEnabled            types.Bool   `tfsdk:"is_logdrain_axiom_enabled"`
	LogdrainAxiomAPIKey               types.String `tfsdk:"logdrain_axiom_api_key"`
	LogdrainAxiomDatasetName          types.String `tfsdk:"logdrain_axiom_dataset_name"`
	IsLogdrainCustomEnabled           types.Bool   `tfsdk:"is_logdrain_custom_enabled"`
	LogdrainCustomConfig              types.String `tfsdk:"logdrain_custom_config"`
	LogdrainCustomConfigParser        types.String `tfsdk:"logdrain_custom_config_parser"`
	IsLogdrainHighlightEnabled        types.Bool   `tfsdk:"is_logdrain_highlight_enabled"`
	LogdrainHighlightProjectID        types.String `tfsdk:"logdrain_highlight_project_id"`
	IsLogdrainNewrelicEnabled         types.Bool   `tfsdk:"is_logdrain_newrelic_enabled"`
	LogdrainNewrelicBaseURI           types.String `tfsdk:"logdrain_newrelic_base_uri"`
	LogdrainNewrelicLicenseKey        types.String `tfsdk:"logdrain_newrelic_license_key"`
	ComposeVersion                    types.String `tfsdk:"compose_version"`
	ComposeVersionCheckedAt           types.String `tfsdk:"compose_version_checked_at"`
	DockerVersion                     types.String `tfsdk:"docker_version"`
	DockerVersionCheckedAt            types.String `tfsdk:"docker_version_checked_at"`
	BackupCompressionCPUPercentage    types.Int64  `tfsdk:"backup_compression_cpu_percentage"`
}

// NewResource returns a new DigitalOcean server resource.
func NewResource() resource.Resource {
	return &digitalOceanServerResource{}
}

func (r *digitalOceanServerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_digitalocean"
}

func (r *digitalOceanServerResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Provisions a DigitalOcean droplet and registers it with Coolify. Requires Coolify >= v4.2.0.\n\n~> **Warning:** Deleting this resource will delete the server from Coolify and cascade-delete all applications, databases, and services deployed on it. The underlying DigitalOcean server is not destroyed; manage its lifecycle separately.\n\n~> **Import note:** DigitalOcean-specific fields (`cloud_provider_token_uuid`, `size`, `region`, `image`, `digitalocean_ssh_key_ids`, `cloud_init_script`) are only sent at creation time and are not returned by the Coolify API. After `terraform import`, these fields will be empty in state. Set them in your configuration before running `terraform plan` to avoid a forced replacement.",
		Attributes:          server.CommonServerAttrs(ctx, digitaloceanSchemaAttributes()),
	}
}

func digitaloceanSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"ip": schema.StringAttribute{
			MarkdownDescription: "The IP address assigned to the server by DigitalOcean.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		// DigitalOcean create-only fields.
		"cloud_provider_token_uuid": schema.StringAttribute{
			MarkdownDescription: "The UUID of the DigitalOcean cloud provider token (from `coolify_cloud_token`). Changing this forces a new resource.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          []validator.String{validate.UUID()},
		},
		"size": schema.StringAttribute{
			MarkdownDescription: "The DigitalOcean server type (e.g., `s-1vcpu-1gb`). Use `coolify_digitalocean_sizes` data source to list available types. Changing this forces a new resource.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"region": schema.StringAttribute{
			MarkdownDescription: "The DigitalOcean region slug (e.g., `nyc1`). Use `coolify_digitalocean_regions` to list available regions. Changing this forces a new resource.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"image": schema.StringAttribute{
			MarkdownDescription: "The OS image to use (e.g., `ubuntu-24-04-x64`). Use `coolify_digitalocean_images` data source to list available images. Changing this forces a new resource.",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"digitalocean_ssh_key_ids": schema.StringAttribute{
			MarkdownDescription: "Comma-separated list of DigitalOcean SSH key numeric IDs. Use `coolify_digitalocean_ssh_keys` to list available keys. Changing this forces a new resource.",
			Optional:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"cloud_init_script": schema.StringAttribute{
			MarkdownDescription: "Cloud-init script to run on server creation. Changing this forces a new resource.",
			Optional:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"instant_validate": schema.BoolAttribute{
			MarkdownDescription: "Whether to validate server connectivity after creation or when this value changes. Defaults to false to match Coolify. The API does not return this field; it only triggers a validation job when true.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
		"enable_ipv6": schema.BoolAttribute{
			MarkdownDescription: "Whether to enable IPv6 on the droplet. Coolify accepts this only when creating the server (`DigitalOceanController::createServer`). The API does not return this flag. Import keeps a configured value for this flag. Other create-only fields can still force a new server. See the import note. Changing a known value forces a new server. Omitting it on create sends Coolify's default (true).",
			Optional:            true,
			Computed:            true,
			PlanModifiers: []planmodifier.Bool{
				boolplanmodifier.UseStateForUnknown(),
				flex.BoolRequiresReplaceIfKnown(),
			},
		},
		"monitoring": schema.BoolAttribute{
			MarkdownDescription: "Whether to enable DigitalOcean monitoring on the droplet. Coolify accepts this only when creating the server (`DigitalOceanController::createServer`). The API does not return this flag. Import keeps a configured value for this flag. Other create-only fields can still force a new server. See the import note. Changing a known value forces a new server. Omitting it on create sends Coolify's default (true).",
			Optional:            true,
			Computed:            true,
			PlanModifiers: []planmodifier.Bool{
				boolplanmodifier.UseStateForUnknown(),
				flex.BoolRequiresReplaceIfKnown(),
			},
		},
	}
}

func (r *digitalOceanServerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *digitalOceanServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	if err := server.RejectUnsupportedServerPublicIPs(r.client, plan.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot set server public IPs", err.Error())
		return
	}
	if err := server.RejectLocalhostServerPublicIPs(ctx, r.client, "", plan.IP.ValueString(), plan.commonPtrs(), server.NullPublicIPState(plan.commonPtrs())); err != nil {
		resp.Diagnostics.AddError("Server public IPs are ignored on localhost", err.Error())
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean"})

	plan.EnableIPv6 = flex.BoolIfNull(plan.EnableIPv6, true)
	plan.Monitoring = flex.BoolIfNull(plan.Monitoring, true)

	input := client.CreateDigitalOceanServerInput{
		Name:                   plan.Name.ValueString(),
		CloudProviderTokenUUID: plan.CloudProviderTokenUUID.ValueString(),
		Region:                 plan.Region.ValueString(),
		Size:                   plan.Size.ValueString(),
		Image:                  plan.Image.ValueString(),
		PrivateKeyUUID:         plan.PrivateKeyUUID.ValueString(),
		EnableIPv6:             flex.BoolValueOrNull(plan.EnableIPv6),
		Monitoring:             flex.BoolValueOrNull(plan.Monitoring),
		InstantValidate:        flex.BoolValueOrNull(plan.InstantValidate),
	}
	sshIDs, err := parseDigitalOceanSSHKeyIDs(plan.DigitalOceanSSHKeyIDs)
	if err != nil {
		resp.Diagnostics.AddError("Invalid digitalocean_ssh_key_ids", err.Error())
		return
	}
	input.DigitalOceanSSHKeyIDs = sshIDs
	flex.SetIfKnown(&input.CloudInitScript, plan.CloudInitScript)

	created, err := r.client.CreateDigitalOceanServer(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating DigitalOcean server",
			fmt.Sprintf("server %q: %s", plan.Name.ValueString(), err))
		return
	}

	plan.UUID = types.StringValue(created.UUID)
	server.NormalizeUnknownCloudServerPlanFields(plan.commonPtrs())

	// Save partial state so the resource is tracked even if the read-back fails.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Cloud create endpoints only accept provider-specific fields; shared
	// settings/core fields need a follow-up PATCH when non-default.
	if err := server.ApplyPostCreateCloudProviderSettings(ctx, r.client, created.UUID, plan.commonPtrs(), &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddWarning(
			"Server settings were not updated",
			fmt.Sprintf("Coolify created server %s, but the follow-up settings update failed: %s. Terraform kept the server. The next plan updates those settings in place.", created.UUID, err),
		)
		server.NullUnknownServerCreateFields(plan.commonPtrs())
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	// Read back for full state.
	srv, err := r.client.GetServer(ctx, created.UUID)
	if err != nil {
		resp.Diagnostics.AddError(
			"DigitalOcean server created but refresh failed",
			fmt.Sprintf("Coolify created DigitalOcean server %s, but the provider could not read it back: %s. %s", created.UUID, err, flex.CreateReadBackTaintedReplace),
		)
		return
	}

	flattenDigitalOceanServer(r.client, srv, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": created.UUID})
}

func (r *digitalOceanServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})

	srv, err := r.client.GetServer(ctx, state.UUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading DigitalOcean server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	flattenDigitalOceanServer(r.client, srv, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *digitalOceanServerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan digitalOceanServerResourceModel
	var cfg digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var stateBuild *types.Bool
	if !req.State.Raw.IsNull() {
		var state digitalOceanServerResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		stateBuild = &state.IsBuildServer
	}
	server.AlignUnconfiguredServerRole(r.client, &cfg.ServerRole, &plan.ServerRole, &plan.IsBuildServer, stateBuild)
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *digitalOceanServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})

	if err := server.RejectUnsupportedServerPublicIPs(r.client, plan.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot set server public IPs", err.Error())
		return
	}
	if err := server.RejectLocalhostServerPublicIPs(ctx, r.client, state.UUID.ValueString(), plan.IP.ValueString(), plan.commonPtrs(), state.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Server public IPs are ignored on localhost", err.Error())
		return
	}
	server.WarnDiskUsageInterval(r.client, plan.ServerDiskUsageNotificationIntervalHours, &resp.Diagnostics)
	server.WarnUnsupportedServerV451(r.client, plan.commonPtrs(), &resp.Diagnostics)
	input := server.BuildServerUpdateInput(plan.commonPtrs(), state.commonPtrs())

	if err := server.SendServerUpdate(ctx, r.client, state.UUID.ValueString(), plan.commonPtrs(), input); err != nil {
		resp.Diagnostics.AddError("Error updating DigitalOcean server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	srv, err := r.client.GetServer(ctx, state.UUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading DigitalOcean server after update", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	flattenDigitalOceanServer(r.client, srv, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "updated resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})
}

func (r *digitalOceanServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state digitalOceanServerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})

	if err := r.client.DeleteServer(ctx, state.UUID.ValueString()); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting DigitalOcean server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": "coolify_server_digitalocean", "uuid": state.UUID.ValueString()})
}

func (r *digitalOceanServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if err := validate.ImportUUID(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

func (m *digitalOceanServerResourceModel) commonPtrs() server.ServerCommonPtrs {
	return server.ServerCommonPtrs{
		UUID: &m.UUID, Name: &m.Name, Description: &m.Description,
		IP: &m.IP, User: &m.User, PrivateKeyUUID: &m.PrivateKeyUUID,
		Port: &m.Port, ConcurrentBuilds: &m.ConcurrentBuilds, DynamicTimeout: &m.DynamicTimeout,
		DeploymentQueueLimit:                     &m.DeploymentQueueLimit,
		ConnectionTimeout:                        &m.ConnectionTimeout,
		ServerDiskUsageNotificationThreshold:     &m.ServerDiskUsageNotificationThreshold,
		ServerDiskUsageNotificationIntervalHours: &m.ServerDiskUsageNotificationIntervalHours,
		ServerDiskUsageCheckFrequency:            &m.ServerDiskUsageCheckFrequency,
		IsBuildServer:                            &m.IsBuildServer, ServerRole: &m.ServerRole, IsReachable: &m.IsReachable, IsUsable: &m.IsUsable,
		InstantValidate: &m.InstantValidate,
		WildcardDomain:  &m.WildcardDomain, IsCloudFlareTunnel: &m.IsCloudFlareTunnel,
		PublicIPv4: &m.PublicIPv4, PublicIPv6: &m.PublicIPv6,
		ServerTimezone: &m.ServerTimezone, IsMetricsEnabled: &m.IsMetricsEnabled,
		IsTerminalEnabled: &m.IsTerminalEnabled, IsSentinelEnabled: &m.IsSentinelEnabled,
		SentinelMetricsHistoryDays: &m.SentinelMetricsHistoryDays, SentinelMetricsRefreshRateSeconds: &m.SentinelMetricsRefreshRateSeconds,
		SentinelPushIntervalSeconds: &m.SentinelPushIntervalSeconds,
		DockerCleanupFrequency:      &m.DockerCleanupFrequency, DockerCleanupThreshold: &m.DockerCleanupThreshold,
		ForceDockerCleanup: &m.ForceDockerCleanup, DeleteUnusedVolumes: &m.DeleteUnusedVolumes,
		DeleteUnusedNetworks: &m.DeleteUnusedNetworks, GenerateExactLabels: &m.GenerateExactLabels,
		ForceDisabled: &m.ForceDisabled, IsJumpServer: &m.IsJumpServer,
		IsSwarmManager: &m.IsSwarmManager, IsSwarmWorker: &m.IsSwarmWorker,
		IsSentinelDebugEnabled: &m.IsSentinelDebugEnabled, DisableApplicationImageRetention: &m.DisableApplicationImageRetention,
		SentinelToken: &m.SentinelToken, SentinelCustomURL: &m.SentinelCustomURL,
		IsLogdrainAxiomEnabled: &m.IsLogdrainAxiomEnabled, LogdrainAxiomAPIKey: &m.LogdrainAxiomAPIKey,
		LogdrainAxiomDatasetName: &m.LogdrainAxiomDatasetName, IsLogdrainCustomEnabled: &m.IsLogdrainCustomEnabled,
		LogdrainCustomConfig: &m.LogdrainCustomConfig, LogdrainCustomConfigParser: &m.LogdrainCustomConfigParser,
		IsLogdrainHighlightEnabled: &m.IsLogdrainHighlightEnabled, LogdrainHighlightProjectID: &m.LogdrainHighlightProjectID,
		IsLogdrainNewrelicEnabled: &m.IsLogdrainNewrelicEnabled, LogdrainNewrelicBaseURI: &m.LogdrainNewrelicBaseURI,
		LogdrainNewrelicLicenseKey: &m.LogdrainNewrelicLicenseKey,
		ComposeVersion:             &m.ComposeVersion, ComposeVersionCheckedAt: &m.ComposeVersionCheckedAt,
		DockerVersion: &m.DockerVersion, DockerVersionCheckedAt: &m.DockerVersionCheckedAt,
		BackupCompressionCPUPercentage: &m.BackupCompressionCPUPercentage,
	}
}

func flattenDigitalOceanServer(c *client.Client, srv *client.Server, model *digitalOceanServerResourceModel) {
	ptrs := model.commonPtrs()
	server.NoteServerCoolifyVersion(c, &ptrs)
	server.FlattenServerCommon(srv, ptrs)
	// enable_ipv6 and monitoring are not on GET. Keep a known state
	// value. Do not invent true after import.
}

func parseDigitalOceanSSHKeyIDs(raw types.String) ([]int64, error) {
	if raw.IsNull() || raw.IsUnknown() || raw.ValueString() == "" {
		return nil, nil
	}
	var ids []int64
	for _, part := range strings.Split(raw.ValueString(), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected comma-separated integer IDs, got %q: %w", part, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &serverResource{}
	_ resource.ResourceWithConfigure   = &serverResource{}
	_ resource.ResourceWithImportState = &serverResource{}
	_ resource.ResourceWithModifyPlan  = &serverResource{}
)

type serverResource struct {
	client *client.Client
}

type serverResourceModel struct {
	Timeouts                                 timeouts.Value `tfsdk:"timeouts"`
	UUID                                     types.String   `tfsdk:"uuid"`
	Name                                     types.String   `tfsdk:"name"`
	Description                              types.String   `tfsdk:"description"`
	IP                                       types.String   `tfsdk:"ip"`
	Port                                     types.Int64    `tfsdk:"port"`
	User                                     types.String   `tfsdk:"user"`
	PrivateKeyUUID                           types.String   `tfsdk:"private_key_uuid"`
	IsBuildServer                            types.Bool     `tfsdk:"is_build_server"`
	ServerRole                               types.String   `tfsdk:"server_role"`
	IsReachable                              types.Bool     `tfsdk:"is_reachable"`
	IsUsable                                 types.Bool     `tfsdk:"is_usable"`
	ConcurrentBuilds                         types.Int64    `tfsdk:"concurrent_builds"`
	DynamicTimeout                           types.Int64    `tfsdk:"dynamic_timeout"`
	DeploymentQueueLimit                     types.Int64    `tfsdk:"deployment_queue_limit"`
	ConnectionTimeout                        types.Int64    `tfsdk:"connection_timeout"`
	ServerDiskUsageNotificationThreshold     types.Int64    `tfsdk:"server_disk_usage_notification_threshold"`
	ServerDiskUsageNotificationIntervalHours types.Int64    `tfsdk:"server_disk_usage_notification_interval_hours"`
	ServerDiskUsageCheckFrequency            types.String   `tfsdk:"server_disk_usage_check_frequency"`
	InstantValidate                          types.Bool     `tfsdk:"instant_validate"`
	RestorePreviousIP                        types.Bool     `tfsdk:"restore_previous_ip"`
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
	SSHHostKey                        types.String `tfsdk:"ssh_host_key"`
	SSHHostKeyFingerprints            types.List   `tfsdk:"ssh_host_key_fingerprints"`
	SSHHostKeyPendingFingerprints     types.List   `tfsdk:"ssh_host_key_pending_fingerprints"`
	RemoveSSHKey                      types.Bool   `tfsdk:"remove_ssh_key"`
	RemoveResourcesFromServer         types.Bool   `tfsdk:"remove_resources_from_server"`
}

// NewResource returns a new server resource.
func NewResource() resource.Resource {
	return &serverResource{}
}

func (r *serverResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server"
}

func (r *serverResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Coolify server.\n\n~> **Warning:** Deleting a server removes its Coolify record and, by default, the containers, volumes, and files of the resources on that machine. Set `remove_resources_from_server` to `false` (Coolify >= v4.7.7) to leave those workloads running.",
		Attributes: CommonServerAttrs(ctx, mergeServerAttrs(sshHostKeyAttrs(), map[string]schema.Attribute{
			"ip": schema.StringAttribute{
				MarkdownDescription: "The IP address of the server. Coolify stores IPv6 in short lowercase form " +
					"(for example `2A01:04F8::0001` is stored as `2a01:4f8::1`). " +
					"When that stored address is the same as this value, Terraform keeps the config text.",
				Required: true,
			},
			"remove_ssh_key": schema.BoolAttribute{
				MarkdownDescription: "On destroy, remove this server's SSH public key from `~/.ssh/authorized_keys` before deleting the Coolify server. " +
					"Coolify refuses the delete when the server still has resources. Requires Coolify >= v4.7.0. Default `false`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"remove_resources_from_server": schema.BoolAttribute{
				MarkdownDescription: "On destroy, with force delete, also remove the containers, volumes, and files of this server's resources from the machine. " +
					"Set `false` to delete those resources only from Coolify and leave them running. Requires Coolify >= v4.7.7 when set to `false`. v4.7.6 fails destroy when `false` is set. " +
					"Default `true`, which matches Coolify and is not sent on the request. Cloud server resources do not expose this attribute and keep the default.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"instant_validate": schema.BoolAttribute{
				MarkdownDescription: "Whether to validate server connectivity immediately after creation or update. " +
					"Coolify defaults to false. The API does not return this field; it only triggers a validation job when true.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"restore_previous_ip": schema.BoolAttribute{
				MarkdownDescription: "Set to true to put back the IP address Coolify replaced with a placeholder " +
					"(`1.2.3.4`, `0.0.0.0`, or `::`) because the server stayed unreachable, and to start validation. " +
					"Coolify answers with a message only (`Previous IP address restored. Validation started.`) and does not return the address. " +
					"The next read stores the restored IP. Requires Coolify >= v4.7.14, or a main image that reports `4.7.13.YYYYMMDD.N` (the same shape after a later tag). " +
					"Tag v4.7.13 does not have `POST /servers/{uuid}/previous-ip/restore`. " +
					"The call runs when this value changes to true, not on every apply. Set it to false, then true, to run it again. " +
					"Do not set it on create. The flag only controls that call. A placeholder `ip` is not written over a stored non-placeholder address, including when the flag is set back to false. " +
					"Set `ip` to a non-placeholder address to change it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		})),
	}
}

func mergeServerAttrs(maps ...map[string]schema.Attribute) map[string]schema.Attribute {
	n := 0
	for _, m := range maps {
		n += len(m)
	}
	out := make(map[string]schema.Attribute, n)
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func (r *serverResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *serverResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan serverResourceModel
	var cfg serverResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state *serverResourceModel
	var stateBuild *types.Bool
	if !req.State.Raw.IsNull() {
		var current serverResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &current)...)
		if resp.Diagnostics.HasError() {
			return
		}
		state = &current
		stateBuild = &current.IsBuildServer
	}
	AlignUnconfiguredServerRole(r.client, &cfg.ServerRole, &plan.ServerRole, &plan.IsBuildServer, stateBuild)
	planRestorePreviousIP(r.client, &plan, &cfg, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *serverResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serverResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := rejectRestorePreviousIPOnCreate(r.client, plan.RestorePreviousIP); err != nil {
		resp.Diagnostics.AddError("Cannot restore the previous IP during create", err.Error())
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	if err := RejectUnsupportedServerPublicIPs(r.client, plan.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot set server public IPs", err.Error())
		return
	}
	if err := RejectLocalhostServerPublicIPs(ctx, r.client, "", plan.IP.ValueString(), plan.commonPtrs(), NullPublicIPState(plan.commonPtrs())); err != nil {
		resp.Diagnostics.AddError("Server public IPs are ignored on localhost", err.Error())
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_server"})

	isBuild := flex.BoolValueOrNull(plan.IsBuildServer)
	role := flex.StringValueOrNull(plan.ServerRole)
	if r.client != nil && r.client.SupportsServerRole() && (role == nil || strings.TrimSpace(*role) == "") && isBuild != nil && !*isBuild {
		// Default false must not invent server_role=both. Coolify 4.4
		// defaults an omitted role to both, and older allow-lists 422
		// the key.
		isBuild = nil
	}
	input := client.CreateServerInput{
		Name:            plan.Name.ValueString(),
		Description:     plan.Description.ValueString(),
		IP:              plan.IP.ValueString(),
		Port:            int(plan.Port.ValueInt64()),
		User:            plan.User.ValueString(),
		PrivateKeyUUID:  plan.PrivateKeyUUID.ValueString(),
		IsBuildServer:   isBuild,
		ServerRole:      role,
		InstantValidate: flex.BoolValueOrNull(plan.InstantValidate),
		SSHHostKey:      sshHostKeyForCreate(plan.SSHHostKey),
	}
	warnUnsupportedSSHHostKey(r.client, plan.SSHHostKey, &resp.Diagnostics)

	created, err := r.client.CreateServer(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating server",
			fmt.Sprintf("server %q (IP %s): %s", plan.Name.ValueString(), plan.IP.ValueString(), err))
		return
	}
	// Do not PATCH description "". Coolify's ConvertEmptyStringsToNull
	// turns that body into null, and a failed call before State.Set
	// would leave the new server untracked.

	plan.UUID = types.StringValue(created.UUID)
	if plan.Description.IsUnknown() {
		plan.Description = types.StringNull()
	}
	if plan.IsReachable.IsUnknown() {
		plan.IsReachable = types.BoolNull()
	}
	if plan.IsUsable.IsUnknown() {
		plan.IsUsable = types.BoolNull()
	}
	if plan.ServerDiskUsageCheckFrequency.IsUnknown() {
		plan.ServerDiskUsageCheckFrequency = types.StringNull()
	}
	if plan.ServerDiskUsageNotificationIntervalHours.IsUnknown() {
		plan.ServerDiskUsageNotificationIntervalHours = types.Int64Null()
	}
	WarnDiskUsageInterval(r.client, plan.ServerDiskUsageNotificationIntervalHours, &resp.Diagnostics)
	WarnUnsupportedServerV451(r.client, plan.commonPtrs(), &resp.Diagnostics)
	resolveInstantValidate(&plan.InstantValidate)
	resolveRestorePreviousIP(&plan.RestorePreviousIP)

	// Save partial state so the resource is tracked even if the read-back fails.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The Create endpoint only accepts core fields (name, ip, port, etc.).
	// Settings like concurrent_builds and dynamic_timeout must be sent via
	// a follow-up PATCH if the user configured non-default values.
	if hasNonDefaultSettings(plan) {
		settingsUpdate := BuildPostCreateSettingsInput(plan.commonPtrs())
		if _, err := r.client.UpdateServer(ctx, created.UUID, settingsUpdate); err != nil {
			resp.Diagnostics.AddWarning(
				"Server settings were not updated",
				fmt.Sprintf("Coolify created server %s, but the follow-up settings update failed: %s. Terraform kept the server. The next plan updates those settings in place.", created.UUID, err),
			)
			NullUnknownServerCreateFields(plan.commonPtrs())
			nullUnknownStringList(&plan.SSHHostKeyFingerprints)
			nullUnknownStringList(&plan.SSHHostKeyPendingFingerprints)
			flex.NormalizeUnknownString(&plan.SSHHostKey)
			flex.NormalizeUnknownBool(&plan.RemoveSSHKey)
			flex.NormalizeUnknownBool(&plan.RemoveResourcesFromServer)
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			return
		}
	}

	// Read back for full state.
	srv, err := r.client.GetServer(ctx, created.UUID)
	if err != nil {
		resp.Diagnostics.AddError(
			flex.CreateReadBackFailedSummary("Server"),
			flex.CreateReadBackFailedDetail("server", created.UUID, err),
		)
		return
	}

	flattenServer(r.client, srv, &plan)
	resolveInstantValidate(&plan.InstantValidate)
	resolveRestorePreviousIP(&plan.RestorePreviousIP)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_server", "uuid": created.UUID})
}

func (r *serverResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serverResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_server", "uuid": state.UUID.ValueString()})

	srv, err := r.client.GetServer(ctx, state.UUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_server", "uuid": state.UUID.ValueString()})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	flattenServer(r.client, srv, &state)
	resolveInstantValidate(&state.InstantValidate)
	resolveRestorePreviousIP(&state.RestorePreviousIP)
	if state.RemoveSSHKey.IsNull() || state.RemoveSSHKey.IsUnknown() {
		state.RemoveSSHKey = types.BoolValue(false)
	}
	if state.RemoveResourcesFromServer.IsNull() || state.RemoveResourcesFromServer.IsUnknown() {
		state.RemoveResourcesFromServer = types.BoolValue(true)
	}
	noteUnappliedSSHHostKey(r.client, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *serverResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan serverResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state serverResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_server", "uuid": state.UUID.ValueString()})
	if err := RejectUnsupportedServerPublicIPs(r.client, plan.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot set server public IPs", err.Error())
		return
	}
	if err := RejectLocalhostServerPublicIPs(ctx, r.client, state.UUID.ValueString(), plan.IP.ValueString(), plan.commonPtrs(), state.commonPtrs()); err != nil {
		resp.Diagnostics.AddError("Server public IPs are ignored on localhost", err.Error())
		return
	}
	WarnDiskUsageInterval(r.client, plan.ServerDiskUsageNotificationIntervalHours, &resp.Diagnostics)
	WarnUnsupportedServerV451(r.client, plan.commonPtrs(), &resp.Diagnostics)

	input := BuildServerUpdateInput(plan.commonPtrs(), state.commonPtrs())
	callRestore, err := prepareRestorePreviousIP(r.client, plan.RestorePreviousIP, state.RestorePreviousIP, &input)
	if err != nil {
		resp.Diagnostics.AddError("Error restoring previous server IP", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}
	omitRestoredPlaceholderIP(plan.IP, state.IP, &input)

	err = SendServerUpdate(ctx, r.client, state.UUID.ValueString(), plan.commonPtrs(), input)
	if err != nil {
		resp.Diagnostics.AddError("Error updating server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}
	if callRestore {
		if err := restoreServerPreviousIP(ctx, r.client, state.UUID.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error restoring previous server IP", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
			return
		}
		// The POST already changed the server. A later host-key, read, or
		// address error must not leave the flag false, or the next apply
		// POSTs again and Coolify answers 422.
		state.RestorePreviousIP = types.BoolValue(true)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if err := syncSSHHostKey(ctx, r.client, state.UUID.ValueString(), plan.SSHHostKey, state.SSHHostKey, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Error updating SSH host key", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	// Read back for full state.
	srv, err := r.client.GetServer(ctx, state.UUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading server after update", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}

	plannedIP := plan.IP
	flattenServer(r.client, srv, &plan)
	// A placeholder that was not sent must stay the planned value. flatten
	// would otherwise store the address Coolify kept. That is an inconsistent
	// result when the plan ip is already known, including when the flag was
	// already true or is turning false and the restore POST did not run.
	keepPlannedPlaceholderIP(plannedIP, &plan)
	if callRestore {
		if err := reconcileRestoredServerIP(ctx, r.client, state.UUID.ValueString(), plannedIP, &plan); err != nil {
			resp.Diagnostics.AddError("Error restoring previous server IP", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
			return
		}
	}
	resolveInstantValidate(&plan.InstantValidate)
	resolveRestorePreviousIP(&plan.RestorePreviousIP)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *serverResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state serverResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": "coolify_server", "uuid": state.UUID.ValueString()})
	r.deleteServerResource(ctx, state, resp)
}

func (r *serverResource) deleteServerResource(ctx context.Context, state serverResourceModel, resp *resource.DeleteResponse) {
	removeKey := !state.RemoveSSHKey.IsNull() && !state.RemoveSSHKey.IsUnknown() && state.RemoveSSHKey.ValueBool()
	opts := client.DeleteServerOptions{RemoveSSHKey: removeKey}
	if !state.RemoveResourcesFromServer.IsNull() && !state.RemoveResourcesFromServer.IsUnknown() && !state.RemoveResourcesFromServer.ValueBool() {
		leaveRunning := false
		opts.RemoveResourcesFromServer = &leaveRunning
	}
	if opts.RemoveSSHKey && (r.client == nil || !r.client.SupportsCoolify47()) {
		ver := "unknown"
		if r.client != nil && r.client.CoolifyVersion != "" {
			ver = r.client.CoolifyVersion
		}
		resp.Diagnostics.AddError(
			"Coolify version cannot remove the server SSH key",
			fmt.Sprintf("This Coolify instance (%s) does not accept remove_ssh_key (added in Coolify v4.7.0). Set remove_ssh_key to false or upgrade Coolify before deleting the server.", ver),
		)
		return
	}
	if err := r.client.DeleteServerWithOptions(ctx, state.UUID.ValueString(), opts); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting server", fmt.Sprintf("server %s: %s", state.UUID.ValueString(), err))
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": "coolify_server", "uuid": state.UUID.ValueString()})
}

func (r *serverResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if err := validate.ImportUUID(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

// hasNonDefaultSettings delegates to the shared HasNonDefaultSettings helper.
func hasNonDefaultSettings(plan serverResourceModel) bool {
	return HasNonDefaultSettings(plan.commonPtrs())
}

func nullUnknownStringList(v *types.List) {
	if v != nil && v.IsUnknown() {
		*v = types.ListNull(types.StringType)
	}
}

func (m *serverResourceModel) commonPtrs() ServerCommonPtrs {
	return ServerCommonPtrs{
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

func flattenServer(c *client.Client, srv *client.Server, model *serverResourceModel) {
	ptrs := model.commonPtrs()
	NoteServerCoolifyVersion(c, &ptrs)
	FlattenServerCommon(srv, ptrs)
	applySSHHostKeyRead(srv, model)
}

// resolveInstantValidate fills the create/update-only trigger after flatten.
// Coolify never returns instant_validate on GET.
func resolveInstantValidate(v *types.Bool) {
	if v.IsNull() || v.IsUnknown() {
		*v = types.BoolValue(false)
	}
}

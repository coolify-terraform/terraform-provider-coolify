package service

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
	_ resource.Resource                   = &serviceResource{}
	_ resource.ResourceWithConfigure      = &serviceResource{}
	_ resource.ResourceWithImportState    = &serviceResource{}
	_ resource.ResourceWithValidateConfig = &serviceResource{}
)

type serviceResource struct {
	client *client.Client
}

type serviceResourceModel struct {
	Timeouts    timeouts.Value `tfsdk:"timeouts"`
	UUID        types.String   `tfsdk:"uuid"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	ProjectUUID types.String   `tfsdk:"project_uuid"`
	ServerUUID  types.String   `tfsdk:"server_uuid"`
	// DestinationUUID is create-only. Coolify GET does not return it; preserve
	// from state after apply.
	DestinationUUID                types.String      `tfsdk:"destination_uuid"`
	EnvironmentName                types.String      `tfsdk:"environment_name"`
	EnvironmentUUID                types.String      `tfsdk:"environment_uuid"`
	Type                           types.String      `tfsdk:"type"`
	Status                         types.String      `tfsdk:"status"`
	DockerCompose                  types.String      `tfsdk:"docker_compose"`
	DockerComposeRaw               types.String      `tfsdk:"docker_compose_raw"`
	ConnectToNetwork               types.Bool        `tfsdk:"connect_to_docker_network"`
	IsContainerLabelEscapeEnabled  types.Bool        `tfsdk:"is_container_label_escape_enabled"`
	ConfigHash                     types.String      `tfsdk:"config_hash"`
	InstantDeploy                  types.Bool        `tfsdk:"instant_deploy"`
	DeleteBackups                  types.Bool        `tfsdk:"delete_backups"`
	RedactAllEnvValuesInLogs       types.Bool        `tfsdk:"redact_all_env_values_in_logs"`
	IncludeCoolifyDefaultVariables types.Bool        `tfsdk:"include_coolify_default_variables"`
	URLs                           []serviceURLModel `tfsdk:"urls"`
	ForceDomainOverride            types.Bool        `tfsdk:"force_domain_override"`
}

type serviceURLModel struct {
	Name types.String `tfsdk:"name"`
	URL  types.String `tfsdk:"url"`
}

func NewResource() resource.Resource {
	return &serviceResource{}
}

func (r *serviceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service"
}

func serviceDeleteBackupsAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "On destroy, also delete this service's database backups and storage backups on the server and on S3. Requires Coolify >= v4.7.7. v4.7.6 ignores the query, so destroy fails instead of leaving the backups behind. Default `false`.",
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(false),
	}
}

func preserveServiceOnlyBool(v *types.Bool, fallback bool) {
	if v.IsNull() || v.IsUnknown() {
		*v = types.BoolValue(fallback)
	}
}

func serviceRedactAllEnvAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "Whether Coolify redacts environment values in service logs. Requires Coolify >= v4.5.0. On older instances the provider keeps the value in state and does not send it.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func (r *serviceResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a service resource on Coolify. A service can be created from the Coolify catalog (using `type`) or from a custom Docker Compose file (using `docker_compose_raw`). These two fields are mutually exclusive.",
		Attributes: map[string]schema.Attribute{
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true, Delete: true}),
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the service.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the service.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "A description of the service.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the project this service belongs to. Changing a known value forces a new resource. " +
					"After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					flex.RequiresReplaceIfKnown(),
				},
				Validators: []validator.String{
					validate.UUID(),
				},
			},
			"server_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the server to deploy the service on. Changing a known value forces a new resource. " +
					"After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					flex.RequiresReplaceIfKnown(),
				},
				Validators: []validator.String{
					validate.UUID(),
				},
			},
			"destination_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the Coolify destination (Docker network) on the server. Create-only; " +
					"changing forces a new resource. Coolify requires this when the server has multiple destinations " +
					"and ignores a mismatched value when only one destination exists. Supported on service create for " +
					"all Coolify versions this provider supports (v4.1.0+; field is in create `$allowedFields`, not " +
					"update). When omitted on a multi-destination server, the client auto-resolves after Coolify " +
					"returns the multi-destination error (prefers network `coolify`). Manage destinations with " +
					"`coolify_destination`. Import cannot recover this value (GET does not return destination UUID). " +
					"Setting it after import stores the configuration value in place. Omit it unless you know the UUID: " +
					"a wrong value is kept, and changing a known value forces a new resource.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					flex.RequiresReplaceIfKnown(),
				},
				Validators: []validator.String{
					validate.UUID(),
				},
			},
			"environment_name": schema.StringAttribute{MarkdownDescription: "Environment name. Defaults to `production` when `environment_uuid` is omitted. Set `environment_uuid` instead when the environment may be renamed. Changing a known name forces a new resource. Do not set both.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{flex.EnvironmentNamePlan()}},
			"environment_uuid": schema.StringAttribute{MarkdownDescription: "Environment UUID from `coolify_environment.uuid`. Create-only. Use this instead of `environment_name` so renaming the environment does not replace this service. Setting this when `environment_name` is already stored, including after import, keeps the service and drops the name from state. It does not move the service. Changing a known UUID forces a new resource. Do not set both this and `environment_name`.", Optional: true, PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()}, Validators: []validator.String{validate.UUID()}},
			"type": schema.StringAttribute{
				MarkdownDescription: "The service type from the Coolify service catalog (e.g., `plausible`, `uptime-kuma`, `minio`). Mutually exclusive with `docker_compose_raw`. See the full list in the Coolify UI under Services > New Service, or in the [Coolify source](https://github.com/coollabsio/coolify/tree/v4.x/templates/service). Changing this forces a new resource.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "The current status of the service (e.g., `running`, `stopped`, `exited`). Read-only.",
				Computed:            true,
			},
			"docker_compose": schema.StringAttribute{
				MarkdownDescription: "The parsed Docker Compose configuration. Requires API token with `read:sensitive` permission.",
				Computed:            true,
				Sensitive:           true,
			},
			"docker_compose_raw": schema.StringAttribute{
				MarkdownDescription: "The raw Docker Compose YAML content. Can be used instead of `type` to create a service from a custom compose file, or to customize a catalog service after creation. " +
					"The provider accepts plain YAML or pre-encoded base64; encoding is handled automatically. Requires API token with `read:sensitive` permission.",
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"connect_to_docker_network": schema.BoolAttribute{
				MarkdownDescription: "Whether the service containers connect to the Coolify Docker network.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_container_label_escape_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether container label escaping is enabled for this service.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"config_hash": schema.StringAttribute{
				MarkdownDescription: "Hash of the current service configuration. Changes when the compose or settings are modified.",
				Computed:            true,
			},
			"instant_deploy": schema.BoolAttribute{
				MarkdownDescription: "Whether to immediately deploy the service after creation. When `true`, Coolify starts the service containers right away. When `false` (default), the service is created but not started.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"delete_backups": serviceDeleteBackupsAttr(),
			"urls": schema.ListNestedAttribute{
				MarkdownDescription: "Domain URL mappings for service containers. Each entry maps a compose service name to one or more comma-separated URLs (e.g., `https://app.example.com`). " +
					"Read-back matches Coolify application FQDNs by container name and keeps this list's configured order. " +
					"Coolify GET may return applications in a different order (typically compose or database insertion order).",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "The service container name as defined in docker-compose (e.g., `web`, `api`).",
							Required:            true,
						},
						"url": schema.StringAttribute{
							MarkdownDescription: "Comma-separated list of URLs to assign to this container (e.g., `https://app.example.com,https://www.example.com`). " +
								"Coolify may store an explicit port separately and return it on the container URL. The provider keeps your string, including host case and comma order, when an explicit port is still that returned port. " +
								"A URL written without a port matches even if Coolify still has a port, because sending it without a port leaves that port in place. " +
								"A different port, path, query, or fragment is stored as Coolify returned it, so the next apply writes your value back.",
							Optional: true,
						},
					},
				},
			},
			"force_domain_override": schema.BoolAttribute{
				MarkdownDescription: "Force domain assignment even if conflicts with other resources are detected. Only relevant when `urls` is set.",
				Optional:            true,
			},
			"redact_all_env_values_in_logs":     serviceRedactAllEnvAttr(),
			"include_coolify_default_variables": serviceIncludeCoolifyDefaultVariablesAttr(),
		},
	}
}

func (r *serviceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

// ValidateConfig checks that exactly one of type or docker_compose_raw is set.
// We use ValidateConfig instead of stringvalidator.ExactlyOneOf because type
// is Optional+Computed with UseStateForUnknown. ExactlyOneOf operates at the
// attribute level and would misfire when the computed value is populated from
// state, incorrectly rejecting configs that only set docker_compose_raw.
//
// Unknown values (from variables, data sources, or other resources) must not
// be treated as absent: ValidateConfig runs before those values are resolved.
func (r *serviceResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var model serviceResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Values that come from variables, data sources or other resources are
	// still unknown when ValidateConfig runs. Treat unknown as "set": the
	// attribute is present in the config, only its value is not resolved yet.
	// Without this, a config like docker_compose_raw = var.compose fails
	// validation with "One of type or docker_compose_raw must be set".
	if model.Type.IsUnknown() || model.DockerComposeRaw.IsUnknown() {
		return
	}

	hasType := !model.Type.IsNull()
	hasCompose := !model.DockerComposeRaw.IsNull()

	if hasType && hasCompose {
		resp.Diagnostics.AddAttributeError(
			path.Root("type"),
			"Conflicting attributes",
			"\"type\" and \"docker_compose_raw\" are mutually exclusive. Use \"type\" to deploy from the Coolify catalog, or \"docker_compose_raw\" to deploy a custom Docker Compose stack.",
		)
	}
	if !hasType && !hasCompose {
		resp.Diagnostics.AddError(
			"Missing required attribute",
			"One of \"type\" or \"docker_compose_raw\" must be set.",
		)
	}
}

func (r *serviceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serviceResourceModel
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

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_service"})

	input := client.CreateServiceInput{
		ServerUUID:  plan.ServerUUID.ValueString(),
		ProjectUUID: plan.ProjectUUID.ValueString(),
	}
	// Null when the user set environment_uuid only. ValueString panics on null.
	flex.SetIfKnown(&input.EnvironmentName, plan.EnvironmentName)
	flex.SetIfKnown(&input.EnvironmentUUID, plan.EnvironmentUUID)
	// Catalog type or custom compose (mutually exclusive, validated in ValidateConfig).
	if !plan.Type.IsNull() && !plan.Type.IsUnknown() {
		input.Type = plan.Type.ValueString()
	}
	if !plan.DockerComposeRaw.IsNull() && !plan.DockerComposeRaw.IsUnknown() {
		encoded := flex.EnsureBase64(plan.DockerComposeRaw.ValueString())
		input.DockerComposeRaw = &encoded
	}
	flex.SetIfKnown(&input.Name, plan.Name)
	flex.SetIfKnown(&input.Description, plan.Description)
	flex.SetIfKnown(&input.DestinationUUID, plan.DestinationUUID)
	input.InstantDeploy = flex.BoolValueOrNull(plan.InstantDeploy)
	input.ConnectToNetwork = flex.BoolValueOrNull(plan.ConnectToNetwork)
	input.IsContainerLabelEscapeEnabled = flex.BoolValueOrNull(plan.IsContainerLabelEscapeEnabled)
	input.RedactAllEnvValuesInLogs = serviceRedactAllEnv(r.client, plan.RedactAllEnvValuesInLogs, &resp.Diagnostics)
	includeVars := serviceIncludeCoolifyDefaultVariables(r.client, plan.IncludeCoolifyDefaultVariables, &resp.Diagnostics)
	input.URLs = expandServiceURLs(plan.URLs)
	if flex.ConfigBoolTrue(ctx, req.Config, path.Root("force_domain_override"), &resp.Diagnostics) && len(input.URLs) > 0 {
		forced := true
		input.ForceDomainOverride = &forced
	}
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateService(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating service",
			fmt.Sprintf("project %s, server %s: %s", plan.ProjectUUID.ValueString(), plan.ServerUUID.ValueString(), err))
		return
	}

	plan.UUID = types.StringValue(created.UUID)
	nullUnknownServiceCreate(&plan)

	// Save partial state so the resource is tracked even if the read-back fails.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	svc, err := r.client.GetService(ctx, created.UUID)
	if err != nil {
		if client.IsNotFound(err) {
			resp.Diagnostics.AddError(
				flex.CreateReadBackFailedSummary("Service"),
				flex.CreateReadBackNotFoundDetail("service", created.UUID),
			)
			return
		}
		resp.Diagnostics.AddError(
			flex.CreateReadBackFailedSummary("Service"),
			flex.CreateReadBackFailedDetail("service", created.UUID, err),
		)
		return
	}

	if includeVars != nil {
		patched, patchErr := r.client.UpdateService(ctx, created.UUID, client.UpdateServiceInput{
			IncludeCoolifyDefaultVariables: includeVars,
		})
		if patchErr != nil {
			resp.Diagnostics.AddWarning(
				"Service setting was not updated",
				fmt.Sprintf("Coolify created service %s, but include_coolify_default_variables was not saved: %s. Terraform kept the service. The next refresh reads the API value, and the next plan sends the setting.", created.UUID, patchErr),
			)
			return
		}
		svc = patched
	}
	flattenService(r.client, svc, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_service", "uuid": created.UUID})
}

// nullUnknownServiceCreate nulls unknown plan values before partial state is
// saved. Terraform rejects unknown values when the read after create fails.
// Known values, including fields the user configured, stay unchanged.
func nullUnknownServiceCreate(plan *serviceResourceModel) {
	if plan.Name.IsUnknown() {
		plan.Name = types.StringNull()
	}
	if plan.Description.IsUnknown() {
		plan.Description = types.StringNull()
	}
	if plan.Type.IsUnknown() {
		plan.Type = types.StringNull()
	}
	if plan.DockerComposeRaw.IsUnknown() {
		plan.DockerComposeRaw = types.StringNull()
	}
	if plan.Status.IsUnknown() {
		plan.Status = types.StringNull()
	}
	if plan.DockerCompose.IsUnknown() {
		plan.DockerCompose = types.StringNull()
	}
	if plan.ConfigHash.IsUnknown() {
		plan.ConfigHash = types.StringNull()
	}
	if plan.ConnectToNetwork.IsUnknown() {
		plan.ConnectToNetwork = types.BoolNull()
	}
	if plan.IsContainerLabelEscapeEnabled.IsUnknown() {
		plan.IsContainerLabelEscapeEnabled = types.BoolNull()
	}
	if plan.RedactAllEnvValuesInLogs.IsUnknown() {
		plan.RedactAllEnvValuesInLogs = types.BoolNull()
	}
	if plan.IncludeCoolifyDefaultVariables.IsUnknown() {
		plan.IncludeCoolifyDefaultVariables = types.BoolNull()
	}
}

func (r *serviceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serviceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_service", "uuid": state.UUID.ValueString()})

	svc, err := r.client.GetService(ctx, state.UUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_service", "uuid": state.UUID.ValueString()})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading service", fmt.Sprintf("service %s: %s", state.UUID.ValueString(), err))
		return
	}

	flattenService(r.client, svc, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *serviceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan serviceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state serviceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuid := state.UUID.ValueString()
	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_service", "uuid": uuid})

	// Auto-encode docker_compose_raw before comparing/sending.
	var encodedComposeRaw *string
	if raw := flex.StringIfChanged(plan.DockerComposeRaw, state.DockerComposeRaw); raw != nil {
		encoded := flex.EnsureBase64(*raw)
		encodedComposeRaw = &encoded
	}
	input := client.UpdateServiceInput{
		Name:                           flex.StringIfChanged(plan.Name, state.Name),
		Description:                    flex.StringIfChanged(plan.Description, state.Description),
		DockerComposeRaw:               encodedComposeRaw,
		ConnectToNetwork:               flex.BoolIfChanged(plan.ConnectToNetwork, state.ConnectToNetwork),
		IsContainerLabelEscapeEnabled:  flex.BoolIfChanged(plan.IsContainerLabelEscapeEnabled, state.IsContainerLabelEscapeEnabled),
		RedactAllEnvValuesInLogs:       serviceRedactAllEnvChanged(r.client, plan.RedactAllEnvValuesInLogs, state.RedactAllEnvValuesInLogs, &resp.Diagnostics),
		IncludeCoolifyDefaultVariables: serviceIncludeCoolifyDefaultVariablesChanged(r.client, plan.IncludeCoolifyDefaultVariables, state.IncludeCoolifyDefaultVariables, &resp.Diagnostics),
		URLs:                           serviceURLsForUpdate(plan.URLs, state.URLs),
	}
	if flex.ConfigBoolTrue(ctx, req.Config, path.Root("force_domain_override"), &resp.Diagnostics) && len(input.URLs) > 0 {
		forced := true
		input.ForceDomainOverride = &forced
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.UpdateService(ctx, uuid, input); err != nil {
		resp.Diagnostics.AddError("Error updating service", fmt.Sprintf("service %s: %s", uuid, err))
		return
	}

	svc, err := r.client.GetService(ctx, uuid)
	if err != nil {
		resp.Diagnostics.AddError("Error reading service after update", fmt.Sprintf("service %s: %s", uuid, err))
		return
	}

	flattenService(r.client, svc, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

const deletePollingErrorSummary = "Error deleting resource"

func addDeletePollingError(resp *resource.DeleteResponse, resourceType, uuid string, err error) {
	detail := fmt.Sprintf(
		"Coolify accepted deletion of %s %s, but the resource was still returned by the API when the provider stopped polling. Terraform will keep it in state.",
		resourceType,
		uuid,
	)
	if err != nil {
		detail = fmt.Sprintf("%s Delete polling failed: %s", detail, err)
	}
	resp.Diagnostics.AddError(deletePollingErrorSummary, detail)
}

func deleteService(ctx context.Context, c *client.Client, resourceType, uuid string, deleteBackups bool, t timeouts.Value, resp *resource.DeleteResponse) {
	deleteTimeout, diags := t.Delete(ctx, 2*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})

	if err := c.DeleteServiceWithOptions(ctx, uuid, client.DeleteBackupsOptions{DeleteBackups: deleteBackups}); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting service", fmt.Sprintf("service %s: %s", uuid, err))
		return
	}
	gone, err := client.PollUntilDeleted(ctx, func(ctx context.Context) error { _, err := c.GetService(ctx, uuid); return err })
	if err != nil || !gone {
		addDeletePollingError(resp, resourceType, uuid, err)
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
}

func (r *serviceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state serviceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteService(ctx, r.client, "coolify_service", state.UUID.ValueString(), state.DeleteBackups.ValueBool(), state.Timeouts, resp)
}

func (r *serviceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parsed, compound, err := validate.ParseCompoundImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	if compound {
		if err := r.client.ValidateResourceOnServer(ctx, parsed.ServerUUID, parsed.UUID, "service"); err != nil {
			resp.Diagnostics.AddError("Invalid compound import ID", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), parsed.ProjectUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_uuid"), parsed.ServerUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), parsed.EnvironmentName)...)
	} else {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), "production")...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid"), parsed.UUID)...)
	resp.Diagnostics.AddWarning(
		"Sensitive fields require token permissions",
		"The Coolify API hides docker_compose and docker_compose_raw unless the API token has \"root\" or \"read:sensitive\" permission. "+
			"If you see unexpected diffs after import, check your token's permissions in the Coolify dashboard under Security > API Tokens.",
	)
}

func serviceIncludeCoolifyDefaultVariablesAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "Include Coolify's default environment variables in this service. Requires Coolify >= v4.5.1. On older instances the provider keeps the value in state and does not send it.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func serviceIncludeCoolifyDefaultVariables(c *client.Client, v types.Bool, diags *diag.Diagnostics) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	if c != nil && !c.SupportsCoolify451() {
		diags.AddWarning(
			"Coolify version does not accept include_coolify_default_variables",
			"Requires Coolify >= v4.5.1. The provider keeps the value in state and does not send it.",
		)
		return nil
	}
	b := v.ValueBool()
	return &b
}

func serviceIncludeCoolifyDefaultVariablesChanged(c *client.Client, plan, state types.Bool, diags *diag.Diagnostics) *bool {
	if c != nil && !c.SupportsCoolify451() {
		if !plan.IsNull() && !plan.IsUnknown() && !plan.Equal(state) {
			diags.AddWarning(
				"Coolify version does not accept include_coolify_default_variables",
				"Requires Coolify >= v4.5.1. The provider keeps the value in state and does not send it.",
			)
		}
		return nil
	}
	return flex.BoolIfChanged(plan, state)
}

func serviceRedactAllEnv(c *client.Client, v types.Bool, diags *diag.Diagnostics) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	if c != nil && !c.SupportsCoolify45() {
		diags.AddWarning(
			"Coolify version does not accept redact_all_env_values_in_logs",
			"Requires Coolify >= v4.5.0. The provider keeps the value in state and does not send it.",
		)
		return nil
	}
	b := v.ValueBool()
	return &b
}

func serviceRedactAllEnvChanged(c *client.Client, plan, state types.Bool, diags *diag.Diagnostics) *bool {
	if c != nil && !c.SupportsCoolify45() {
		if !plan.IsNull() && !plan.IsUnknown() && !plan.Equal(state) {
			diags.AddWarning(
				"Coolify version does not accept redact_all_env_values_in_logs",
				"Requires Coolify >= v4.5.0. The provider keeps the value in state and does not send it.",
			)
		}
		return nil
	}
	return flex.BoolIfChanged(plan, state)
}

func flattenService(c *client.Client, svc *client.Service, model *serviceResourceModel) {
	model.UUID = types.StringValue(svc.UUID)
	model.Name = flex.StringFromAPI(svc.Name, model.Name)
	model.Description = flex.StringFromAPI(svc.Description, model.Description)
	model.Status = flex.StringToFramework(svc.Status)
	// instant_deploy and delete_backups are not returned by GET.
	// Preserve a known value; default to false on import.
	preserveServiceOnlyBool(&model.InstantDeploy, false)
	preserveServiceOnlyBool(&model.DeleteBackups, false)
	model.DockerCompose = flex.StringToFramework(svc.DockerCompose)
	model.DockerComposeRaw = preserveDockerComposeRaw(model.DockerComposeRaw, svc.DockerComposeRaw)
	model.ConfigHash = flex.StringToFramework(svc.ConfigHash)
	if svc.ConnectToNetwork != nil {
		model.ConnectToNetwork = types.BoolValue(*svc.ConnectToNetwork)
	} else {
		model.ConnectToNetwork = types.BoolNull()
	}
	if svc.IsContainerLabelEscapeEnabled != nil {
		model.IsContainerLabelEscapeEnabled = types.BoolValue(*svc.IsContainerLabelEscapeEnabled)
	} else {
		model.IsContainerLabelEscapeEnabled = types.BoolNull()
	}
	if svc.RedactAllEnvValuesInLogs != nil {
		model.RedactAllEnvValuesInLogs = types.BoolValue(*svc.RedactAllEnvValuesInLogs)
	}
	if c != nil && !c.SupportsCoolify451() && !model.IncludeCoolifyDefaultVariables.IsNull() && !model.IncludeCoolifyDefaultVariables.IsUnknown() {
		// Keep the configured value. Older Coolify rejects the write and may
		// still return a stored default.
	} else if svc.IncludeCoolifyDefaultVariables != nil {
		model.IncludeCoolifyDefaultVariables = types.BoolValue(*svc.IncludeCoolifyDefaultVariables)
	}

	// Immutable fields: only update if the API returns them because
	// Coolify may omit these from the GET response.
	if svc.Type != "" {
		model.Type = types.StringValue(svc.Type)
	}
	if svc.ProjectUUID != "" {
		model.ProjectUUID = types.StringValue(svc.ProjectUUID)
	}
	if svc.ServerUUID != "" {
		model.ServerUUID = types.StringValue(svc.ServerUUID)
	}
	// GET may include the environment's current name. Copy it only when this
	// resource is not addressed by UUID. Copying the name back while a UUID
	// is stored would clear it again on every plan.
	if svc.EnvironmentName != "" && !flex.KnownNonEmpty(model.EnvironmentUUID) {
		model.EnvironmentName = flex.StringToFramework(svc.EnvironmentName)
	}

	model.URLs = flattenServiceURLs(svc.Applications, model.URLs)
	// force_domain_override is request-only, never returned by the API.
	// Preserve the user's value in state; it is not read back.
}

// flattenServiceURLs reconstructs URL mappings from the service's applications.
// Only populates urls if the user configured them (current != nil). Coolify
// auto-assigns FQDNs to catalog services, so the API may return application
// FQDNs even when the user didn't set urls. Without this guard, the flatten
// causes "inconsistent result after apply" (plan had null, state has values).
//
// Coolify GET loads applications as an unordered hasMany, so API list order
// can differ from HCL. Match by container name and keep the configured order.
func flattenServiceURLs(apps []client.ServiceApplication, current []serviceURLModel) []serviceURLModel {
	if current == nil {
		// User didn't configure urls; don't populate from API.
		return nil
	}
	if len(apps) == 0 {
		return current
	}
	byName := make(map[string]client.ServiceApplication, len(apps))
	for _, app := range apps {
		if app.Name == "" {
			continue
		}
		byName[app.Name] = app
	}
	out := make([]serviceURLModel, 0, len(current))
	for _, cfg := range current {
		app, ok := byName[cfg.Name.ValueString()]
		apiURL := serviceApplicationURL(app)
		if !ok || apiURL == "" {
			out = append(out, cfg)
			continue
		}
		url := types.StringValue(apiURL)
		if serviceURLEquivalent(cfg.URL.ValueString(), apiURL) {
			url = cfg.URL
		}
		out = append(out, serviceURLModel{
			Name: cfg.Name,
			URL:  url,
		})
	}
	return out
}

// serviceApplicationURL is the URL Coolify shows for the container.
// On Coolify >= v4.3.15, fqdn has no explicit port and url puts it back.
// Older responses omit url, so fqdn is the only value.
func serviceApplicationURL(app client.ServiceApplication) string {
	if app.URL != "" {
		return app.URL
	}
	return app.FQDN
}

// serviceURLEquivalent reports whether the configured URL matches the
// container URL Coolify returned. Scheme and host case and comma order are
// not differences. Path, query, and fragment case are. An explicit configured
// port matches only that same port. A configured URL with no port matches
// even when the returned URL has one: Coolify keeps a stored port when the
// written URL omits it, so planning that port back would never converge.
// ServiceURLEquivalent reports whether a configured service URL matches the
// URL Coolify returned. See serviceURLEquivalent.
func ServiceURLEquivalent(configured, api string) bool {
	return serviceURLEquivalent(configured, api)
}

func serviceURLEquivalent(configured, api string) bool {
	left := serviceURLReadParts(configured)
	right := serviceURLReadParts(api)
	if len(left) != len(right) {
		return false
	}
	sortServiceURLReadParts(left)
	sortServiceURLReadParts(right)
	for i := range left {
		if left[i].key != right[i].key {
			return false
		}
		if !left[i].hasPort {
			continue
		}
		if !right[i].hasPort || left[i].port != right[i].port {
			return false
		}
	}
	return true
}

type serviceURLReadPart struct {
	key     string
	port    int64
	hasPort bool
}

func serviceURLReadParts(raw string) []serviceURLReadPart {
	out := make([]serviceURLReadPart, 0, strings.Count(raw, ",")+1)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, serviceURLReadPartFrom(part))
	}
	return out
}

func serviceURLReadPartFrom(raw string) serviceURLReadPart {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return serviceURLReadPart{key: raw}
	}
	part := serviceURLReadPart{}
	if rawPort := u.Port(); rawPort != "" {
		parsed, err := strconv.ParseInt(rawPort, 10, 64)
		if err != nil {
			return serviceURLReadPart{key: raw}
		}
		part.port = parsed
		part.hasPort = true
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Hostname())
	part.key = u.String()
	return part
}

func sortServiceURLReadParts(parts []serviceURLReadPart) {
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].key != parts[j].key {
			return parts[i].key < parts[j].key
		}
		if parts[i].hasPort != parts[j].hasPort {
			return !parts[i].hasPort
		}
		return parts[i].port < parts[j].port
	})
}

// serviceURLTokenKey is the plan-versus-state key. The port stays in the
// key so editing or removing a port still sends an update.
func serviceURLTokenKey(s string) string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, normalizeServiceURL(p))
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func normalizeServiceURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" {
		u.Host = host + ":" + port
	} else {
		u.Host = host
	}
	return u.String()
}

// expandServiceURLs converts the Terraform model to the client input format.
func expandServiceURLs(urls []serviceURLModel) []client.ServiceURL {
	if len(urls) == 0 {
		return nil
	}
	result := make([]client.ServiceURL, len(urls))
	for i, u := range urls {
		result[i] = client.ServiceURL{
			Name: u.Name.ValueString(),
			URL:  u.URL.ValueString(),
		}
	}
	return result
}

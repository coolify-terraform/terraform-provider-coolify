package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &storageResource{}
	_ resource.ResourceWithConfigure   = &storageResource{}
	_ resource.ResourceWithImportState = &storageResource{}
)

// storageResource manages a persistent storage volume on a Coolify
// application, service, or database.
type storageResource struct {
	client *client.Client
}

// storageResourceModel maps the resource schema to Go types.
type storageResourceModel struct {
	UUID                   types.String `tfsdk:"uuid"`
	ApplicationUUID        types.String `tfsdk:"application_uuid"`
	ServiceUUID            types.String `tfsdk:"service_uuid"`
	DatabaseUUID           types.String `tfsdk:"database_uuid"`
	ResourceUUID           types.String `tfsdk:"resource_uuid"`
	Name                   types.String `tfsdk:"name"`
	MountPath              types.String `tfsdk:"mount_path"`
	HostPath               types.String `tfsdk:"host_path"`
	IsPreviewSuffixEnabled types.Bool   `tfsdk:"is_preview_suffix_enabled"`
}

// NewResource returns a new storageResource instance.
func NewResource() resource.Resource {
	return &storageResource{}
}

func (r *storageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage"
}

func (r *storageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a persistent storage volume on a Coolify application, service, or database.\n\n" +
			"~> **Note:** Each instance requires a List API call to read because the Coolify API does not " +
			"provide a singular GET endpoint for storage volumes. Large numbers of these resources " +
			"on a single parent resource may cause slower plan/apply times due to this API limitation.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the persistent storage.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the application to attach the storage to. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(
						path.MatchRoot("service_uuid"),
						path.MatchRoot("database_uuid"),
					),
					validate.UUID(),
				},
			},
			"service_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the service that contains the target application or database. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. When set, `resource_uuid` must also be provided to identify which sub-resource within the service the storage attaches to. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"database_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the database to attach the storage to. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"resource_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the application or database within a service that the storage attaches to. Required when `service_uuid` is set because Coolify services contain multiple sub-resources and the storage must target a specific one. Ignored for `application_uuid` and `database_uuid`. Changing this forces a new resource.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the persistent storage. Note: Coolify prepends an internal resource UUID to this name (e.g., `my-vol` becomes `{resource-uuid}-my-vol`).",
				Required:            true,
			},
			"mount_path": schema.StringAttribute{
				MarkdownDescription: "The mount path inside the container.",
				Required:            true,
			},
			"host_path": schema.StringAttribute{
				MarkdownDescription: "Not accepted by the Coolify storage API. Persistent volume create and update " +
					"reject `host_path` with HTTP 422. Omit this attribute. Coolify creates a Docker volume. " +
					"A host directory bind is `coolify_directory_mount` on Coolify >= 4.4.0. " +
					"Data sources can still read a host path that was set in the Coolify UI.",
				Optional: true,
				Validators: []validator.String{
					hostPathNotAcceptedValidator{},
				},
			},
			"is_preview_suffix_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether Coolify appends a `-pr-N` suffix for preview deployments. " +
					"Coolify default is `true`. Not accepted on create; when set to `false`, the provider " +
					"applies it with a post-create update (Coolify storage create allow-list omits this field).",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
		},
	}
}

func (r *storageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

// resolveParent determines the API parent type and UUID from the model.
func resolveParent(model *storageResourceModel) (parentType, parentUUID string, ok bool) {
	if !model.ApplicationUUID.IsNull() && !model.ApplicationUUID.IsUnknown() {
		return "applications", model.ApplicationUUID.ValueString(), true
	}
	if !model.ServiceUUID.IsNull() && !model.ServiceUUID.IsUnknown() {
		return "services", model.ServiceUUID.ValueString(), true
	}
	if !model.DatabaseUUID.IsNull() && !model.DatabaseUUID.IsUnknown() {
		return "databases", model.DatabaseUUID.ValueString(), true
	}
	return "", "", false
}

func (r *storageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan storageResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_storage"})

	if !plan.ServiceUUID.IsNull() && !plan.ServiceUUID.IsUnknown() {
		if plan.ResourceUUID.IsNull() || plan.ResourceUUID.IsUnknown() {
			resp.Diagnostics.AddError(
				"Missing resource_uuid for service storage",
				"When creating storage on a service, resource_uuid must be set to the UUID of the nested application or database inside the service.",
			)
			return
		}
	}

	parentType, parentUUID, ok := resolveParent(&plan)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	// is_preview_suffix_enabled and host_path are not on the create allow-list
	// (type, name, mount_path, content, and file-storage fields). Sending
	// either one returns 422 "This field is not allowed."
	input := client.CreateStorageInput{
		Type:      "persistent",
		Name:      plan.Name.ValueString(),
		MountPath: plan.MountPath.ValueString(),
	}
	flex.SetIfKnown(&input.ResourceUUID, plan.ResourceUUID)

	createResp, err := r.client.CreateStorage(ctx, parentType, parentUUID, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating persistent storage", fmt.Sprintf("storage on %s: %s", parentUUID, err))
		return
	}

	plan.UUID = types.StringValue(createResp.UUID)
	if plan.ResourceUUID.IsUnknown() {
		plan.ResourceUUID = types.StringNull()
	}
	// Save partial state so a post-create PATCH failure still tracks the volume.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	patchErr := r.applyPreviewSuffixAfterCreate(ctx, parentType, parentUUID, createResp.UUID, plan)
	if patchErr != nil {
		// An error diagnostic would taint the volume, and the next apply
		// would delete it. Leave the configured value in state so this
		// apply matches the plan. The next plan reads Coolify's true and
		// updates the flag in place.
		resp.Diagnostics.AddWarning(
			"Preview suffix was not updated",
			fmt.Sprintf("Coolify created storage %s with is_preview_suffix_enabled true. The follow-up update failed: %s. Terraform kept the volume. The next plan updates the flag in place.", createResp.UUID, patchErr),
		)
	}

	r.finalizeCreateState(ctx, parentType, parentUUID, createResp.UUID, &plan, resp)
	if patchErr != nil {
		plan.IsPreviewSuffixEnabled = types.BoolValue(false)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_storage", "uuid": createResp.UUID})
}

// applyPreviewSuffixAfterCreate PATCHes is_preview_suffix_enabled when the plan
// wants false (Coolify create rejects this field; default on create is true).
func (r *storageResource) applyPreviewSuffixAfterCreate(ctx context.Context, parentType, parentUUID, uuid string, plan storageResourceModel) error {
	if plan.IsPreviewSuffixEnabled.IsNull() || plan.IsPreviewSuffixEnabled.IsUnknown() || plan.IsPreviewSuffixEnabled.ValueBool() {
		return nil
	}
	v := false
	upd := client.UpdateStorageInput{
		UUID:                   &uuid,
		Type:                   "persistent",
		IsPreviewSuffixEnabled: &v,
	}
	if err := r.client.UpdateStorage(ctx, parentType, parentUUID, upd); err != nil {
		return fmt.Errorf("storage %s was created, but updating is_preview_suffix_enabled failed: %w", uuid, err)
	}
	return nil
}

// finalizeCreateState reads the volume back after create (or falls back to plan defaults).
func (r *storageResource) finalizeCreateState(ctx context.Context, parentType, parentUUID, uuid string, plan *storageResourceModel, resp *resource.CreateResponse) {
	storages, listErr := r.client.ListStorages(ctx, parentType, parentUUID)
	if listErr != nil {
		tflog.Warn(ctx, "read-back after create failed, using plan values", map[string]interface{}{
			"resource_type": "coolify_storage", "uuid": uuid, "error": listErr.Error(),
		})
		ensurePreviewSuffixDefault(plan)
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		return
	}
	if !flattenStorageFromList(storages, plan) {
		ensurePreviewSuffixDefault(plan)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func ensurePreviewSuffixDefault(m *storageResourceModel) {
	if m.IsPreviewSuffixEnabled.IsNull() || m.IsPreviewSuffixEnabled.IsUnknown() {
		m.IsPreviewSuffixEnabled = types.BoolValue(true)
	}
}

func (r *storageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state storageResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_storage", "uuid": state.UUID.ValueString()})

	parentType, parentUUID, ok := resolveParent(&state)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	storages, err := r.client.ListStorages(ctx, parentType, parentUUID)
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_storage", "uuid": state.UUID.ValueString()})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading persistent storages", fmt.Sprintf("storage %s: %s", state.UUID.ValueString(), err))
		return
	}

	if !flattenStorageFromList(storages, &state) {
		tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_storage", "uuid": state.UUID.ValueString()})
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *storageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan storageResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state storageResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_storage", "uuid": plan.UUID.ValueString()})

	parentType, parentUUID, ok := resolveParent(&plan)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	input := client.UpdateStorageInput{
		UUID:                   flex.StringValueOrNull(plan.UUID),
		Type:                   "persistent",
		Name:                   flex.StringIfChanged(plan.Name, state.Name),
		MountPath:              flex.StringIfChanged(plan.MountPath, state.MountPath),
		IsPreviewSuffixEnabled: flex.BoolIfChanged(plan.IsPreviewSuffixEnabled, state.IsPreviewSuffixEnabled),
	}

	err := r.client.UpdateStorage(ctx, parentType, parentUUID, input)
	if err != nil {
		resp.Diagnostics.AddError("Error updating persistent storage", fmt.Sprintf("storage %s: %s", plan.UUID.ValueString(), err))
		return
	}

	// Read-back via list+filter to catch any server-side normalization
	// (e.g. Coolify prefixes storage names with an internal resource UUID).
	storages, listErr := r.client.ListStorages(ctx, parentType, parentUUID)
	if listErr != nil {
		// If list fails, fall back to plan values since the PATCH was accepted.
		tflog.Warn(ctx, "read-back after update failed, using plan values", map[string]interface{}{"resource_type": "coolify_storage", "uuid": plan.UUID.ValueString(), "error": listErr.Error()})
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	if !flattenStorageFromList(storages, &plan) {
		tflog.Warn(ctx, "storage not found in read-back after update, using plan values", map[string]interface{}{"resource_type": "coolify_storage", "uuid": plan.UUID.ValueString()})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *storageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state storageResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": "coolify_storage", "uuid": state.UUID.ValueString()})

	parentType, parentUUID, ok := resolveParent(&state)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	err := r.client.DeleteStorage(ctx, parentType, parentUUID, state.UUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting persistent storage", fmt.Sprintf("storage %s: %s", state.UUID.ValueString(), err))
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": "coolify_storage", "uuid": state.UUID.ValueString()})
}

// flattenStorageFromList finds the storage matching state.UUID in the list
// and updates the state model. Returns false if not found.
func flattenStorageFromList(storages []client.Storage, state *storageResourceModel) bool {
	for _, s := range storages {
		if s.UUID != state.UUID.ValueString() {
			continue
		}
		// Coolify prefixes storage names with an internal resource UUID
		// (for example, "resource-uuid-my-storage"). Preserve the
		// user's original name to avoid a perpetual diff.
		apiName := s.Name
		stateName := state.Name.ValueString()
		if stateName != "" && apiName != stateName && strings.HasSuffix(apiName, "-"+stateName) {
			apiName = stateName
		}
		state.Name = types.StringValue(apiName)
		state.MountPath = types.StringValue(s.MountPath)
		// The storage API does not accept host_path. Keep resource state null
		// so a path set in the UI does not plan a change the API would reject.
		state.HostPath = types.StringNull()
		if s.IsPreviewSuffixEnabled != nil {
			state.IsPreviewSuffixEnabled = types.BoolValue(*s.IsPreviewSuffixEnabled)
		} else if state.IsPreviewSuffixEnabled.IsNull() || state.IsPreviewSuffixEnabled.IsUnknown() {
			state.IsPreviewSuffixEnabled = types.BoolValue(true)
		}
		if s.ResourceUUID != "" {
			state.ResourceUUID = types.StringValue(s.ResourceUUID)
		}
		return true
	}
	return false
}

// hostPathNotAcceptedValidator rejects a configured host_path. Coolify
// v4.4.2 persistent storage create and update both return 422 for that key.
type hostPathNotAcceptedValidator struct{}

func (hostPathNotAcceptedValidator) Description(context.Context) string {
	return "host_path is not accepted by the Coolify storage API"
}

func (hostPathNotAcceptedValidator) MarkdownDescription(context.Context) string {
	return "host_path is not accepted by the Coolify storage API"
}

func (hostPathNotAcceptedValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.ValueString() == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(
		req.Path,
		"host_path is not accepted",
		"Coolify persistent storage create and update reject host_path with HTTP 422 (this field is not allowed). Omit host_path. Coolify creates a Docker volume.",
	)
}

func (r *storageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	validate.ImportParentChild(ctx, req, resp,
		[]string{"application", "service", "database"}, "storage")
}

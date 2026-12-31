package directorymount

import (
	"context"
	"fmt"
	"strings"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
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
	_ resource.Resource                   = (*directoryMountResource)(nil)
	_ resource.ResourceWithConfigure      = (*directoryMountResource)(nil)
	_ resource.ResourceWithImportState    = (*directoryMountResource)(nil)
	_ resource.ResourceWithValidateConfig = (*directoryMountResource)(nil)
)

type directoryMountResource struct {
	client *client.Client
}

type directoryMountModel struct {
	ApplicationUUID        types.String `tfsdk:"application_uuid"`
	FsPath                 types.String `tfsdk:"fs_path"`
	MountPath              types.String `tfsdk:"mount_path"`
	ReadOnly               types.Bool   `tfsdk:"read_only"`
	UUID                   types.String `tfsdk:"uuid"`
	IsPreviewSuffixEnabled types.Bool   `tfsdk:"is_preview_suffix_enabled"`
}

func NewResource() resource.Resource {
	return &directoryMountResource{}
}

func (r *directoryMountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_directory_mount"
}

func (r *directoryMountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Binds an existing host directory into an application container (`POST /applications/{uuid}/storages` with `type=file` and `is_directory=true`). " +
			"Requires Coolify >= 4.4.0. Empty versions, 4.3.0, older releases, unparseable strings, and 4.4 release candidates are refused. " +
			"A later pre-release such as `4.8.0-rc.1` and a main-channel version such as `4.7.13.YYYYMMDD.N` are allowed. " +
			"Apply does not create the directory and does not deploy the application. Destroy removes the Coolify row only when the live `fs_path` is already canonical and outside `/data/coolify/applications/{application_uuid}`. " +
			"The host directory is not deleted. `read_only` is stored as a trailing `:ro` on `mount_path` because Coolify compose has no separate read-only field. " +
			"The token needs `read`, `write`, and `deploy` (or `root`). Destroy on Coolify >= 4.6.0 also needs `delete`. " +
			"Coolify's outside-path check is lexical and does not resolve symlinks.",
		Attributes: map[string]schema.Attribute{
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the application that receives the bind.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"fs_path": schema.StringAttribute{
				MarkdownDescription: "Absolute host directory. It must already exist on the destination server. " +
					"The path must be outside `/data/coolify/applications/{application_uuid}` after the same normalization Coolify uses, and it must already be that canonical path (`//`, `.`, and `..` are rejected). " +
					"Changing this forces a new resource. The provider does not create or delete the directory.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"mount_path": schema.StringAttribute{
				MarkdownDescription: "Absolute path inside the container. Must not contain `:`, empty segments, `.`, or `..`. The provider appends `:ro` when `read_only` is true.",
				Required:            true,
			},
			"read_only": schema.BoolAttribute{
				MarkdownDescription: "When true, Coolify stores `mount_path` with a trailing `:ro`. There is no `read_only` JSON field. Default `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the file storage row.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"is_preview_suffix_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether a preview deploy bind-mounts `fs_path` with `-pr-N` appended. Coolify's default is `true`, and create rejects this field, so `false` is sent with a follow-up update. " +
					"The stored row keeps the original path. Set `false` for a shared directory. Tag v4.4.0 does not append `-pr-N`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
		},
	}
}

func (r *directoryMountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *directoryMountResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg directoryMountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.FsPath.IsUnknown() || cfg.ApplicationUUID.IsUnknown() || cfg.MountPath.IsUnknown() {
		return
	}
	if cfg.FsPath.IsNull() || cfg.ApplicationUUID.IsNull() || cfg.MountPath.IsNull() {
		return
	}
	if err := directoryMountPathSafe(cfg.ApplicationUUID.ValueString(), cfg.FsPath.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("fs_path"), "Invalid directory mount path", err.Error())
	}
	if err := containerMountPathSafe(cfg.MountPath.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("mount_path"), "Invalid container mount path", err.Error())
	}
}

func (r *directoryMountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan directoryMountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.directoryMountVersionError(); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot manage directory mounts", err.Error())
		return
	}
	if err := requireKnownMount(&plan); err != nil {
		resp.Diagnostics.AddError("Invalid directory mount", err.Error())
		return
	}
	appUUID := plan.ApplicationUUID.ValueString()
	tflog.Debug(ctx, "creating resource", map[string]interface{}{
		"resource_type": "coolify_directory_mount",
		"fs_path":       plan.FsPath.ValueString(),
	})
	uuid, err := r.client.CreateDirectoryMount(ctx, appUUID, client.CreateDirectoryMountInput{
		Type:        "file",
		IsDirectory: true,
		FsPath:      plan.FsPath.ValueString(),
		MountPath:   apiMountPath(plan.MountPath.ValueString(), plan.ReadOnly.ValueBool()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating directory mount", fmt.Sprintf("creating directory mount on application %s: %s", appUUID, err))
		return
	}
	plan.UUID = types.StringValue(uuid)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	patchErr := r.applyPreviewSuffixAfterCreate(ctx, appUUID, uuid, plan)
	if patchErr != nil {
		resp.Diagnostics.AddWarning(
			"Preview suffix was not updated",
			fmt.Sprintf("Coolify created directory mount %s with is_preview_suffix_enabled true. The follow-up update failed: %s. Terraform kept the mount. The next plan updates the flag in place.", uuid, patchErr),
		)
	}
	if err := r.readBack(ctx, appUUID, &plan); err != nil {
		resp.Diagnostics.AddError("Error reading directory mount", fmt.Sprintf("reading directory mount %s: %s", uuid, err))
		return
	}
	if patchErr != nil {
		plan.IsPreviewSuffixEnabled = types.BoolValue(false)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{
		"resource_type": "coolify_directory_mount",
		"uuid":          uuid,
	})
}

func (r *directoryMountResource) applyPreviewSuffixAfterCreate(ctx context.Context, appUUID, uuid string, plan directoryMountModel) error {
	if plan.IsPreviewSuffixEnabled.IsNull() || plan.IsPreviewSuffixEnabled.IsUnknown() || plan.IsPreviewSuffixEnabled.ValueBool() {
		return nil
	}
	v := false
	err := r.client.UpdateDirectoryMount(ctx, appUUID, client.UpdateDirectoryMountInput{
		UUID:                   uuid,
		Type:                   "file",
		IsPreviewSuffixEnabled: &v,
	})
	if err != nil {
		return fmt.Errorf("directory mount %s was created, but updating is_preview_suffix_enabled failed: %w", uuid, err)
	}
	return nil
}

func (r *directoryMountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state directoryMountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.directoryMountVersionError(); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot manage directory mounts", err.Error())
		return
	}
	appUUID := state.ApplicationUUID.ValueString()
	storageUUID := state.UUID.ValueString()
	tflog.Debug(ctx, "reading resource", map[string]interface{}{
		"resource_type": "coolify_directory_mount",
		"uuid":          storageUUID,
	})
	row, found, missingParent, err := r.findFileStorage(ctx, appUUID, storageUUID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading directory mount", fmt.Sprintf("reading directory mount %s: %s", storageUUID, err))
		return
	}
	if missingParent || !found {
		tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{
			"resource_type": "coolify_directory_mount",
			"uuid":          storageUUID,
		})
		resp.State.RemoveResource(ctx)
		return
	}
	if err := explainFileStorage(row); err != nil {
		resp.Diagnostics.AddError("Error reading directory mount", fmt.Sprintf("reading directory mount %s: %s", storageUUID, err))
		return
	}
	if err := applyFileStorage(&state, row); err != nil {
		resp.Diagnostics.AddError("Error reading directory mount", fmt.Sprintf("reading directory mount %s: %s", storageUUID, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *directoryMountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state directoryMountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.directoryMountVersionError(); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot manage directory mounts", err.Error())
		return
	}
	if err := requireKnownMount(&plan); err != nil {
		resp.Diagnostics.AddError("Invalid directory mount", err.Error())
		return
	}
	appUUID := plan.ApplicationUUID.ValueString()
	storageUUID := plan.UUID.ValueString()
	input := client.UpdateDirectoryMountInput{UUID: storageUUID, Type: "file"}
	planAPI := apiMountPath(plan.MountPath.ValueString(), plan.ReadOnly.ValueBool())
	stateAPI := apiMountPath(state.MountPath.ValueString(), state.ReadOnly.ValueBool())
	if planAPI != stateAPI {
		input.MountPath = &planAPI
	}
	input.IsPreviewSuffixEnabled = flex.BoolIfChanged(plan.IsPreviewSuffixEnabled, state.IsPreviewSuffixEnabled)
	if input.MountPath != nil || input.IsPreviewSuffixEnabled != nil {
		if err := r.client.UpdateDirectoryMount(ctx, appUUID, input); err != nil {
			resp.Diagnostics.AddError("Error updating directory mount", fmt.Sprintf("updating directory mount %s: %s", storageUUID, err))
			return
		}
	}
	if err := r.readBack(ctx, appUUID, &plan); err != nil {
		resp.Diagnostics.AddError("Error reading directory mount", fmt.Sprintf("reading directory mount %s: %s", storageUUID, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *directoryMountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state directoryMountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	appUUID := state.ApplicationUUID.ValueString()
	storageUUID := state.UUID.ValueString()
	tflog.Debug(ctx, "deleting resource", map[string]interface{}{
		"resource_type": "coolify_directory_mount",
		"uuid":          storageUUID,
	})
	if err := r.deleteIfSafe(ctx, appUUID, storageUUID); err != nil {
		resp.Diagnostics.AddError("Error deleting directory mount", err.Error())
	}
}

func (r *directoryMountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	validate.ImportParentChild(ctx, req, resp, []string{"application"}, "storage")
}

func (r *directoryMountResource) directoryMountVersionError() error {
	ver := ""
	if r.client != nil {
		ver = r.client.CoolifyVersion
		if r.client.SupportsApplicationDirectoryMount() {
			return nil
		}
	}
	return fmt.Errorf("connected Coolify version %q cannot manage application directory mounts. Allowed: 4.4.0 and later tags, 4.8.0-rc.1, and 4.7.13.YYYYMMDD.N. Refused: empty, 4.3.0, older than 4.4.0, 4.4 release candidates, and unparseable versions", ver)
}

func requireKnownMount(plan *directoryMountModel) error {
	if plan.ApplicationUUID.IsNull() || plan.ApplicationUUID.IsUnknown() || plan.ApplicationUUID.ValueString() == "" {
		return fmt.Errorf("application_uuid is unknown or empty")
	}
	if plan.FsPath.IsNull() || plan.FsPath.IsUnknown() || strings.TrimSpace(plan.FsPath.ValueString()) == "" {
		return fmt.Errorf("fs_path is unknown or empty")
	}
	if plan.MountPath.IsNull() || plan.MountPath.IsUnknown() || plan.MountPath.ValueString() == "" {
		return fmt.Errorf("mount_path is unknown or empty")
	}
	if plan.ReadOnly.IsNull() || plan.ReadOnly.IsUnknown() {
		return fmt.Errorf("read_only is unknown")
	}
	if err := directoryMountPathSafe(plan.ApplicationUUID.ValueString(), plan.FsPath.ValueString()); err != nil {
		return err
	}
	return containerMountPathSafe(plan.MountPath.ValueString())
}

func (r *directoryMountResource) readBack(ctx context.Context, appUUID string, plan *directoryMountModel) error {
	row, found, missingParent, err := r.findFileStorage(ctx, appUUID, plan.UUID.ValueString())
	if readBackUsesPlan(err, missingParent, found) {
		tflog.Warn(ctx, "read-back failed, using plan values", map[string]interface{}{
			"resource_type": "coolify_directory_mount",
			"uuid":          plan.UUID.ValueString(),
		})
		return nil
	}
	if err := explainFileStorage(row); err != nil {
		return err
	}
	return applyFileStorage(plan, row)
}

func (r *directoryMountResource) findFileStorage(ctx context.Context, appUUID, storageUUID string) (client.ApplicationFileStorage, bool, bool, error) {
	rows, err := r.client.ListApplicationFileStorages(ctx, appUUID)
	if err != nil {
		if client.IsNotFound(err) {
			return client.ApplicationFileStorage{}, false, true, nil
		}
		return client.ApplicationFileStorage{}, false, false, err
	}
	for _, row := range rows {
		if row.UUID == storageUUID {
			return row, true, false, nil
		}
	}
	return client.ApplicationFileStorage{}, false, false, nil
}

func readBackUsesPlan(err error, missingParent, found bool) bool {
	return err != nil || missingParent || !found
}

func explainFileStorage(row client.ApplicationFileStorage) error {
	if !row.IsDirectory {
		return fmt.Errorf("is_directory is false")
	}
	if row.IsHostFile {
		return fmt.Errorf("is_host_file is true")
	}
	return nil
}

func applyFileStorage(state *directoryMountModel, row client.ApplicationFileStorage) error {
	container, readOnly, err := splitAPIMountPath(row.MountPath)
	if err != nil {
		return err
	}
	state.FsPath = types.StringValue(row.FsPath)
	state.MountPath = types.StringValue(container)
	state.ReadOnly = types.BoolValue(readOnly)
	if row.IsPreviewSuffixEnabled == nil {
		state.IsPreviewSuffixEnabled = types.BoolValue(true)
	} else {
		state.IsPreviewSuffixEnabled = types.BoolValue(*row.IsPreviewSuffixEnabled)
	}
	if row.UUID != "" {
		state.UUID = types.StringValue(row.UUID)
	}
	return nil
}

func (r *directoryMountResource) deleteIfSafe(ctx context.Context, appUUID, storageUUID string) error {
	if err := r.directoryMountVersionError(); err != nil {
		return err
	}
	row, found, missingParent, err := r.findFileStorage(ctx, appUUID, storageUUID)
	if err != nil {
		return fmt.Errorf("reading directory mount %s: %w", storageUUID, err)
	}
	if missingParent || !found {
		return nil
	}
	if err := directoryMountDeleteRefusal(appUUID, row); err != nil {
		return fmt.Errorf("deleting directory mount %s: %w; DELETE was not called", storageUUID, err)
	}
	if err := r.client.DeleteStorage(ctx, "applications", appUUID, storageUUID); err != nil {
		if client.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("deleting directory mount %s: %w", storageUUID, err)
	}
	return nil
}

func directoryMountDeleteRefusal(appUUID string, row client.ApplicationFileStorage) error {
	if !row.IsDirectory {
		return fmt.Errorf("is_directory is false")
	}
	if row.IsHostFile {
		return fmt.Errorf("is_host_file is true")
	}
	if _, _, err := splitAPIMountPath(row.MountPath); err != nil {
		return err
	}
	return directoryMountPathSafe(appUUID, row.FsPath)
}

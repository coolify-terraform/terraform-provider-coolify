package applicationarchive

import (
	"context"
	"fmt"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const deployTypeName = "coolify_application_archive_deploy"

var (
	_ resource.Resource                   = (*deployRes)(nil)
	_ resource.ResourceWithConfigure      = (*deployRes)(nil)
	_ resource.ResourceWithImportState    = (*deployRes)(nil)
	_ resource.ResourceWithModifyPlan     = (*deployRes)(nil)
	_ resource.ResourceWithValidateConfig = (*deployRes)(nil)
)

type deployRes struct{ client *client.Client }

type deployModel struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	ArchivePath     types.String `tfsdk:"archive_path"`
	UploadID        types.String `tfsdk:"upload_id"`
	Triggers        types.Map    `tfsdk:"triggers"`
	DeploymentUUID  types.String `tfsdk:"deployment_uuid"`
	SHA             types.String `tfsdk:"sha"`
	FQDN            types.String `tfsdk:"fqdn"`
	Link            types.String `tfsdk:"link"`
	ArchiveSHA256   types.String `tfsdk:"archive_sha256"`
}

func NewDeployResource() resource.Resource { return &deployRes{} }

func (r *deployRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_archive_deploy"
}

func (r *deployRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Uploads an archive and deploys it as the current version of an existing archive application. Requires Coolify >= v4.8.0 and the deploy ability. Set `archive_path` or `upload_id`. A changed file deploys again. Destroy does not delete the application.",
		Attributes: map[string]schema.Attribute{
			"application_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the archive application.", Required: true, PlanModifiers: replace, Validators: []validator.String{validate.UUID()}},
			"archive_path":     schema.StringAttribute{MarkdownDescription: "Local path of the archive to upload.", Optional: true, PlanModifiers: replace},
			"upload_id": schema.StringAttribute{
				MarkdownDescription: "Upload id from a completed upload. Set this instead of archive_path, or leave it empty and the provider fills it.",
				Optional:            true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{validate.UUID()},
			},
			"triggers":        schema.MapAttribute{MarkdownDescription: "Values that, when changed, deploy the archive again.", Optional: true, ElementType: types.StringType, PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()}},
			"deployment_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the queued deployment.", Computed: true, PlanModifiers: keep},
			"sha":             schema.StringAttribute{MarkdownDescription: "Site version Coolify stored for this deploy.", Computed: true, PlanModifiers: keep},
			"fqdn":            schema.StringAttribute{MarkdownDescription: "Domains of the application.", Computed: true, PlanModifiers: keep},
			"link":            schema.StringAttribute{MarkdownDescription: "Coolify UI link for the application.", Computed: true, PlanModifiers: keep},
			"archive_sha256":  schema.StringAttribute{MarkdownDescription: "SHA-256 of the local archive. A different file deploys again.", Computed: true, PlanModifiers: keep},
		},
	}
}

func (r *deployRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *deployRes) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg deployModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	pathSet := !cfg.ArchivePath.IsNull() && !cfg.ArchivePath.IsUnknown()
	idSet := !cfg.UploadID.IsNull() && !cfg.UploadID.IsUnknown()
	if pathSet == idSet {
		resp.Diagnostics.AddError("Archive source", "Set one of archive_path or upload_id.")
	}
}

func (r *deployRes) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state deployModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || plan.ArchivePath.IsNull() || plan.ArchivePath.IsUnknown() || state.ArchiveSHA256.IsNull() || state.ArchiveSHA256.IsUnknown() || state.ArchiveSHA256.ValueString() == "" {
		return
	}
	sum, err := hashFile(plan.ArchivePath.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("archive_path"), "Cannot read archive", err.Error())
		return
	}
	if sum != state.ArchiveSHA256.ValueString() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("archive_sha256"))
	}
}

func (r *deployRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan deployModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	appUUID := plan.ApplicationUUID.ValueString()
	uploadID := ""
	if !plan.UploadID.IsNull() && !plan.UploadID.IsUnknown() {
		uploadID = plan.UploadID.ValueString()
	}
	plan.ArchiveSHA256 = types.StringValue("")
	plan.SHA = types.StringValue("")
	if !plan.ArchivePath.IsNull() && !plan.ArchivePath.IsUnknown() {
		sum, err := hashFile(plan.ArchivePath.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("archive_path"), "Cannot read archive", err.Error())
			return
		}
		plan.ArchiveSHA256 = types.StringValue(sum)
		var sha string
		uploadID, sha, err = stageArchive(ctx, r.client, plan.ArchivePath.ValueString(), appUUID)
		if err != nil {
			resp.Diagnostics.AddError("Error uploading static archive", err.Error())
			return
		}
		plan.UploadID = types.StringValue(uploadID)
		if sha != "" {
			plan.SHA = types.StringValue(sha)
		}
	}
	tflog.Debug(ctx, "deploying static archive", map[string]any{"application_uuid": appUUID})
	result, err := r.client.DeployStaticArchive(ctx, appUUID, uploadID)
	if err != nil {
		resp.Diagnostics.AddError("Error deploying static archive", fmt.Sprintf("application %s: %s", appUUID, err))
		return
	}
	plan.DeploymentUUID = types.StringValue(result.DeploymentUUID)
	if result.SHA != "" {
		plan.SHA = types.StringValue(result.SHA)
	} else if plan.SHA.IsNull() || plan.SHA.IsUnknown() {
		plan.SHA = types.StringValue("")
	}
	plan.FQDN = stringOrEmpty(result.Domains)
	plan.Link = stringOrEmpty(result.Link)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *deployRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *deployRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(deployTypeName, resp)
}
func (r *deployRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *deployRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(deployTypeName, resp)
}

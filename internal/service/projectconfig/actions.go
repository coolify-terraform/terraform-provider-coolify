package projectconfig

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	planType     = "coolify_project_config_plan"
	tplPlanType  = "coolify_project_config_template_plan"
	tplType      = "coolify_project_config_template"
	applyType    = "coolify_project_config_apply"
	revisionType = "coolify_project_config_revision_action"
)

func replaceString() []planmodifier.String {
	return []planmodifier.String{stringplanmodifier.RequiresReplace()}
}

func uuidAttr(desc string, required bool) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: desc, Required: required, Optional: !required, PlanModifiers: replaceString(), Validators: []validator.String{validate.UUID()}}
}

type planRes struct{ client *client.Client }
type planModel struct {
	EnvironmentUUID types.String `tfsdk:"environment_uuid"`
	File            types.String `tfsdk:"file"`
	Plan            types.String `tfsdk:"plan"`
}

func NewPlanResource() resource.Resource { return &planRes{} }
func (r *planRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_plan"
}
func (r *planRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Plans a coolify.json file against an environment. Nothing is changed. Requires Coolify >= v4.8.0. Destroy does not call the API. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"environment_uuid": uuidAttr("UUID of the environment.", true),
			"file":             schema.StringAttribute{MarkdownDescription: "The coolify.json file as text.", Required: true, PlanModifiers: replaceString()},
			"plan":             schema.StringAttribute{MarkdownDescription: "The plan as JSON.", Computed: true},
		},
	}
}
func (r *planRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}
func (r *planRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan planModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	raw, err := r.client.PlanEnvironmentConfig(ctx, plan.EnvironmentUUID.ValueString(), plan.File.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error planning project config", err.Error())
		return
	}
	plan.Plan = types.StringValue(compactRaw(raw))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *planRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *planRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(planType, resp)
}
func (r *planRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *planRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(planType, resp)
}

type templatePlanModel struct {
	EnvironmentUUID types.String `tfsdk:"environment_uuid"`
	Repository      types.String `tfsdk:"repository"`
	Branch          types.String `tfsdk:"branch"`
	FilePath        types.String `tfsdk:"file_path"`
	SourceType      types.String `tfsdk:"source_type"`
	SourceUUID      types.String `tfsdk:"source_uuid"`
	ServerUUID      types.String `tfsdk:"server_uuid"`
	DestinationUUID types.String `tfsdk:"destination_uuid"`
	Plan            types.String `tfsdk:"plan"`
}

type templateModel struct {
	EnvironmentUUID types.String `tfsdk:"environment_uuid"`
	Repository      types.String `tfsdk:"repository"`
	Branch          types.String `tfsdk:"branch"`
	FilePath        types.String `tfsdk:"file_path"`
	SourceType      types.String `tfsdk:"source_type"`
	SourceUUID      types.String `tfsdk:"source_uuid"`
	ServerUUID      types.String `tfsdk:"server_uuid"`
	DestinationUUID types.String `tfsdk:"destination_uuid"`
	Commit          types.String `tfsdk:"commit"`
	Resources       types.String `tfsdk:"resources"`
}

func templateAttrs(includeCommit bool) map[string]schema.Attribute {
	attrs := map[string]schema.Attribute{
		"environment_uuid": uuidAttr("UUID of the environment.", true),
		"repository":       schema.StringAttribute{MarkdownDescription: "Repository URL, or owner/name for a git app.", Required: true, PlanModifiers: replaceString()},
		"branch":           schema.StringAttribute{MarkdownDescription: "Git branch.", Required: true, PlanModifiers: replaceString()},
		"file_path":        schema.StringAttribute{MarkdownDescription: "Path of coolify.json. The default is coolify.json.", Optional: true, PlanModifiers: replaceString()},
		"source_type":      schema.StringAttribute{MarkdownDescription: "public, github_app, gitlab_app, gitea_app, or deploy_key.", Required: true, PlanModifiers: replaceString(), Validators: []validator.String{stringvalidator.OneOf("public", "github_app", "gitlab_app", "gitea_app", "deploy_key")}},
		"source_uuid":      schema.StringAttribute{MarkdownDescription: "UUID of the git app or private key. Required unless source_type is public.", Optional: true, PlanModifiers: replaceString()},
		"server_uuid":      uuidAttr("Server that reads the file.", true),
		"destination_uuid": uuidAttr("Destination on that server when it has more than one.", false),
	}
	if includeCommit {
		attrs["commit"] = schema.StringAttribute{MarkdownDescription: "Commit of the plan. Omit it to use the branch head.", Optional: true, PlanModifiers: replaceString()}
		attrs["resources"] = schema.StringAttribute{MarkdownDescription: "JSON array of created resources, each with uuid, type, and name.", Computed: true}
	} else {
		attrs["plan"] = schema.StringAttribute{MarkdownDescription: "The plan as JSON. Its commit can be passed to coolify_project_config_template.", Computed: true}
	}
	return attrs
}

func templateInput(repo, branch, sourceType, server, filePath, sourceUUID, dest, commit types.String, withCommit bool) client.ProjectConfigTemplateInput {
	in := client.ProjectConfigTemplateInput{
		Repository: repo.ValueString(), Branch: branch.ValueString(), SourceType: sourceType.ValueString(), ServerUUID: server.ValueString(),
	}
	flex.SetIfKnown(&in.FilePath, filePath)
	flex.SetIfKnown(&in.SourceUUID, sourceUUID)
	flex.SetIfKnown(&in.DestinationUUID, dest)
	if withCommit {
		flex.SetIfKnown(&in.Commit, commit)
	}
	return in
}

type templatePlanRes struct{ client *client.Client }

func NewTemplatePlanResource() resource.Resource { return &templatePlanRes{} }
func (r *templatePlanRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_template_plan"
}
func (r *templatePlanRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{MarkdownDescription: "Plans the resources a coolify.json template would create. Nothing is changed. Requires Coolify >= v4.8.0. Destroy does not call the API. Import is not supported.", Attributes: templateAttrs(false)}
}
func (r *templatePlanRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}
func (r *templatePlanRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan templatePlanModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	raw, err := r.client.PlanProjectConfigTemplate(ctx, plan.EnvironmentUUID.ValueString(), templateInput(plan.Repository, plan.Branch, plan.SourceType, plan.ServerUUID, plan.FilePath, plan.SourceUUID, plan.DestinationUUID, types.StringNull(), false))
	if err != nil {
		resp.Diagnostics.AddError("Error planning project config template", err.Error())
		return
	}
	plan.Plan = types.StringValue(compactRaw(raw))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *templatePlanRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *templatePlanRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(tplPlanType, resp)
}
func (r *templatePlanRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *templatePlanRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(tplPlanType, resp)
}

type templateRes struct{ client *client.Client }

func NewTemplateResource() resource.Resource { return &templateRes{} }
func (r *templateRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_template"
}
func (r *templateRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{MarkdownDescription: "Creates resources from coolify.json once. They are normal resources after that, and nothing is deployed. Requires Coolify >= v4.8.0. Destroy does not delete the created resources. Import is not supported.", Attributes: templateAttrs(true)}
}
func (r *templateRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}
func (r *templateRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan templateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateProjectConfigTemplate(ctx, plan.EnvironmentUUID.ValueString(), templateInput(plan.Repository, plan.Branch, plan.SourceType, plan.ServerUUID, plan.FilePath, plan.SourceUUID, plan.DestinationUUID, plan.Commit, true))
	if err != nil {
		resp.Diagnostics.AddError("Error creating project config template", err.Error())
		return
	}
	encoded, err := json.Marshal(created)
	if err != nil {
		resp.Diagnostics.AddError("Error creating project config template", err.Error())
		return
	}
	plan.Resources = types.StringValue(compactRaw(encoded))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *templateRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *templateRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(tplType, resp)
}
func (r *templateRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *templateRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(tplType, resp)
}

type applyRes struct{ client *client.Client }
type applyModel struct {
	LinkUUID     types.String `tfsdk:"link_uuid"`
	File         types.String `tfsdk:"file"`
	Status       types.String `tfsdk:"status"`
	RevisionUUID types.String `tfsdk:"revision_uuid"`
	Revision     types.String `tfsdk:"revision"`
}

func NewApplyResource() resource.Resource { return &applyRes{} }
func (r *applyRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_apply"
}
func (r *applyRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Applies coolify.json for a link. API mode requires `file`. Git mode must omit `file` and reads the branch. Requires Coolify >= v4.8.0 and the deploy ability. Destroy does not roll back. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"link_uuid":     uuidAttr("UUID of the coolify.json link.", true),
			"file":          schema.StringAttribute{MarkdownDescription: "coolify.json text. Required for api mode. Omit it for git mode.", Optional: true, PlanModifiers: replaceString()},
			"status":        schema.StringAttribute{MarkdownDescription: "Revision status.", Computed: true},
			"revision_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the revision this apply created.", Computed: true},
			"revision":      schema.StringAttribute{MarkdownDescription: "The revision as JSON.", Computed: true},
		},
	}
}
func (r *applyRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}
func (r *applyRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan applyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sendFile := !plan.File.IsNull() && !plan.File.IsUnknown()
	file := ""
	if sendFile {
		file = plan.File.ValueString()
	}
	rev, err := r.client.ApplyProjectConfig(ctx, plan.LinkUUID.ValueString(), file, sendFile)
	if err != nil {
		resp.Diagnostics.AddError("Error applying project config", err.Error())
		return
	}
	setRevision(&plan.Status, &plan.RevisionUUID, &plan.Revision, rev)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *applyRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *applyRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(applyType, resp)
}
func (r *applyRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *applyRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(applyType, resp)
}

type revisionRes struct{ client *client.Client }
type revisionModel struct {
	RevisionUUID types.String `tfsdk:"revision_uuid"`
	Action       types.String `tfsdk:"action"`
	DeleteData   types.List   `tfsdk:"delete_data"`
	Status       types.String `tfsdk:"status"`
	Revision     types.String `tfsdk:"revision"`
}

func NewRevisionActionResource() resource.Resource { return &revisionRes{} }
func (r *revisionRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_revision_action"
}
func (r *revisionRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Approves, releases, or retries one coolify.json revision. Requires Coolify >= v4.8.0. `delete_data` is sent only for approve, and only lists keys the plan removes. Destroy does not undo the action. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"revision_uuid": uuidAttr("UUID of the revision.", true),
			"action":        schema.StringAttribute{MarkdownDescription: "approve, release, or retry.", Required: true, PlanModifiers: replaceString(), Validators: []validator.String{stringvalidator.OneOf("approve", "release", "retry")}},
			"delete_data":   schema.ListAttribute{MarkdownDescription: "Keys of resources this plan removes whose data should be deleted. Approve only.", Optional: true, ElementType: types.StringType, PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()}},
			"status":        schema.StringAttribute{MarkdownDescription: "Revision status after the action.", Computed: true},
			"revision":      schema.StringAttribute{MarkdownDescription: "The revision as JSON.", Computed: true},
		},
	}
}
func (r *revisionRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}
func (r *revisionRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan revisionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var rev *client.ProjectConfigRevision
	var err error
	switch plan.Action.ValueString() {
	case "approve":
		var keys []string
		if !plan.DeleteData.IsNull() && !plan.DeleteData.IsUnknown() {
			resp.Diagnostics.Append(plan.DeleteData.ElementsAs(ctx, &keys, false)...)
			if resp.Diagnostics.HasError() {
				return
			}
		}
		rev, err = r.client.ApproveProjectConfigRevision(ctx, plan.RevisionUUID.ValueString(), keys)
	case "release":
		rev, err = r.client.ReleaseProjectConfigRevision(ctx, plan.RevisionUUID.ValueString())
	default:
		rev, err = r.client.RetryProjectConfigRevision(ctx, plan.RevisionUUID.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Error running project config revision action", fmt.Sprintf("%s: %s", plan.Action.ValueString(), err))
		return
	}
	setRevision(&plan.Status, &plan.RevisionUUID, &plan.Revision, rev)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *revisionRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *revisionRes) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(revisionType, resp)
}
func (r *revisionRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *revisionRes) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(revisionType, resp)
}

func setRevision(status, id, raw *types.String, rev *client.ProjectConfigRevision) {
	*status = types.StringValue(rev.Status)
	encoded, err := json.Marshal(rev)
	if err != nil {
		*raw = types.StringValue("")
	} else {
		*raw = types.StringValue(compactRaw(encoded))
	}
	if rev.UUID != "" {
		*id = types.StringValue(rev.UUID)
	}
}

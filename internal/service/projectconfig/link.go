package projectconfig

import (
	"context"
	"fmt"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = (*linkRes)(nil)
	_ resource.ResourceWithConfigure      = (*linkRes)(nil)
	_ resource.ResourceWithImportState    = (*linkRes)(nil)
	_ resource.ResourceWithValidateConfig = (*linkRes)(nil)
)

type linkRes struct{ client *client.Client }

type linkModel struct {
	UUID                    types.String `tfsdk:"uuid"`
	Project                 types.String `tfsdk:"project"`
	Environment             types.String `tfsdk:"environment"`
	Mode                    types.String `tfsdk:"mode"`
	AutoApply               types.Bool   `tfsdk:"auto_apply"`
	Repository              types.String `tfsdk:"repository"`
	Branch                  types.String `tfsdk:"branch"`
	FilePath                types.String `tfsdk:"file_path"`
	SourceType              types.String `tfsdk:"source_type"`
	SourceUUID              types.String `tfsdk:"source_uuid"`
	ServerUUID              types.String `tfsdk:"server_uuid"`
	DestinationUUID         types.String `tfsdk:"destination_uuid"`
	Suspended               types.Bool   `tfsdk:"suspended"`
	EnvironmentUUID         types.String `tfsdk:"environment_uuid"`
	SuspendedAt             types.String `tfsdk:"suspended_at"`
	LastAppliedRevisionUUID types.String `tfsdk:"last_applied_revision_uuid"`
	CreatedAt               types.String `tfsdk:"created_at"`
	WebhookSecret           types.String `tfsdk:"webhook_secret"`
	WebhookURLs             types.Map    `tfsdk:"webhook_urls"`
}

func NewLinkResource() resource.Resource { return &linkRes{} }

func (r *linkRes) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_link"
}

func (r *linkRes) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Links an environment to coolify.json. Requires Coolify >= v4.8.0. Destroy disconnects the link and leaves the resources in place. `suspended` true calls suspend. `suspended` false calls resume with confirm=1, which applies the latest file.",
		Attributes:          linkAttrs(),
	}
}

func linkAttrs() map[string]schema.Attribute {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	return map[string]schema.Attribute{
		"uuid":                       schema.StringAttribute{MarkdownDescription: "UUID of the link.", Computed: true, PlanModifiers: keep},
		"project":                    schema.StringAttribute{MarkdownDescription: "Project name. Coolify creates the project when it does not exist.", Required: true, PlanModifiers: replace},
		"environment":                schema.StringAttribute{MarkdownDescription: "Environment name. Coolify creates the environment when it does not exist.", Required: true, PlanModifiers: replace},
		"mode":                       schema.StringAttribute{MarkdownDescription: "api or git.", Required: true, PlanModifiers: replace, Validators: []validator.String{stringvalidator.OneOf("api", "git")}},
		"auto_apply":                 schema.BoolAttribute{MarkdownDescription: "Apply safe changes without waiting. Omit it to leave Coolify's value.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}},
		"repository":                 schema.StringAttribute{MarkdownDescription: "Git repository. Required when mode is git.", Optional: true, PlanModifiers: replace},
		"branch":                     schema.StringAttribute{MarkdownDescription: "Git branch. Required when mode is git.", Optional: true, PlanModifiers: replace},
		"file_path":                  schema.StringAttribute{MarkdownDescription: "Path of coolify.json in the repository. Coolify's default is coolify.json.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}},
		"source_type":                schema.StringAttribute{MarkdownDescription: "public, github_app, gitlab_app, gitea_app, or deploy_key. Required when mode is git.", Optional: true, PlanModifiers: replace, Validators: []validator.String{stringvalidator.OneOf("public", "github_app", "gitlab_app", "gitea_app", "deploy_key")}},
		"source_uuid":                schema.StringAttribute{MarkdownDescription: "UUID of the git app or private key. Required unless source_type is public.", Optional: true, PlanModifiers: replace},
		"server_uuid":                schema.StringAttribute{MarkdownDescription: "Server that reads the file. Required when mode is git. A change plans the file again.", Optional: true, Computed: true, PlanModifiers: keep, Validators: []validator.String{validate.UUID()}},
		"destination_uuid":           schema.StringAttribute{MarkdownDescription: "Destination on that server. Required when the server has more than one destination.", Optional: true, Computed: true, PlanModifiers: keep, Validators: []validator.String{validate.UUID()}},
		"suspended":                  schema.BoolAttribute{MarkdownDescription: "True suspends the link. False resumes it and applies the latest file (confirm=1).", Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}},
		"environment_uuid":           schema.StringAttribute{MarkdownDescription: "UUID of the linked environment.", Computed: true, PlanModifiers: keep},
		"suspended_at":               schema.StringAttribute{MarkdownDescription: "When the link was suspended. Empty when it is not suspended.", Computed: true, PlanModifiers: keep},
		"last_applied_revision_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the last applied revision.", Computed: true, PlanModifiers: keep},
		"created_at":                 schema.StringAttribute{MarkdownDescription: "When the link was created.", Computed: true, PlanModifiers: keep},
		"webhook_secret":             schema.StringAttribute{MarkdownDescription: "Git webhook secret. Coolify returns it on create. Later reads keep the stored value.", Computed: true, Sensitive: true, PlanModifiers: keep},
		"webhook_urls":               schema.MapAttribute{MarkdownDescription: "Manual webhook URLs returned on git create, keyed by provider.", Computed: true, ElementType: types.StringType, PlanModifiers: []planmodifier.Map{mapplanmodifier.UseStateForUnknown()}},
	}
}

func (r *linkRes) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *linkRes) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg linkModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateGitLink(cfg, true, &resp.Diagnostics)
}

func validateGitLink(cfg linkModel, allowUnknown bool, diags *diag.Diagnostics) {
	if cfg.Mode.IsUnknown() || cfg.Mode.IsNull() || cfg.Mode.ValueString() != "git" {
		return
	}
	requireKnown(diags, cfg.Repository, "repository", allowUnknown)
	requireKnown(diags, cfg.Branch, "branch", allowUnknown)
	requireKnown(diags, cfg.SourceType, "source_type", allowUnknown)
	requireKnown(diags, cfg.ServerUUID, "server_uuid", allowUnknown)
	if !cfg.SourceType.IsUnknown() && !cfg.SourceType.IsNull() && cfg.SourceType.ValueString() != "public" {
		requireKnown(diags, cfg.SourceUUID, "source_uuid", allowUnknown)
	}
}

func requireKnown(diags *diag.Diagnostics, v types.String, name string, allowUnknown bool) {
	if diags == nil {
		return
	}
	// A reference is unknown during plan. Reject it only on apply.
	if allowUnknown && v.IsUnknown() {
		return
	}
	if v.IsNull() || v.IsUnknown() || v.ValueString() == "" {
		diags.AddAttributeError(path.Root(name), "Missing git field", name+" is required when mode is git.")
	}
}

func (r *linkRes) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan linkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateGitLink(plan, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	input := linkCreateInput(plan)
	tflog.Debug(ctx, "creating project config link", map[string]any{"project": input.Project, "mode": input.Mode})
	created, err := r.client.CreateProjectConfigLink(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating project config link", err.Error())
		return
	}
	// Save the UUID before suspend or read-back. A later error must leave
	// the link in state so the next apply does not create a second one.
	plan.UUID = types.StringValue(created.UUID)
	nullUnknownLink(&plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.syncSuspended(ctx, created.UUID, false, plan.Suspended); err != nil {
		resp.Diagnostics.AddError(
			"Error suspending project config link",
			fmt.Sprintf("Coolify created project config link %s, but suspend failed: %s. %s", created.UUID, err, flex.CreateReadBackTaintedReplace),
		)
		return
	}
	got, err := r.client.GetProjectConfigLink(ctx, created.UUID)
	if err != nil {
		if client.IsNotFound(err) {
			flex.AddCreateReadBackNotFoundError(resp, "project config link", created.UUID)
			return
		}
		flex.AddCreateReadBackError(resp, "project config link", created.UUID, err)
		return
	}
	flattenLink(ctx, got, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func nullUnknownLink(plan *linkModel) {
	nullString := func(v *types.String) {
		if v.IsUnknown() {
			*v = types.StringNull()
		}
	}
	nullString(&plan.Repository)
	nullString(&plan.Branch)
	nullString(&plan.FilePath)
	nullString(&plan.SourceType)
	nullString(&plan.SourceUUID)
	nullString(&plan.ServerUUID)
	nullString(&plan.DestinationUUID)
	nullString(&plan.EnvironmentUUID)
	nullString(&plan.SuspendedAt)
	nullString(&plan.LastAppliedRevisionUUID)
	nullString(&plan.CreatedAt)
	nullString(&plan.WebhookSecret)
	if plan.AutoApply.IsUnknown() {
		plan.AutoApply = types.BoolNull()
	}
	if plan.Suspended.IsUnknown() {
		plan.Suspended = types.BoolNull()
	}
	if plan.WebhookURLs.IsUnknown() {
		plan.WebhookURLs = types.MapNull(types.StringType)
	}
}

func linkCreateInput(plan linkModel) client.CreateProjectConfigLinkInput {
	input := client.CreateProjectConfigLinkInput{
		Project: plan.Project.ValueString(), Environment: plan.Environment.ValueString(), Mode: plan.Mode.ValueString(),
	}
	flex.SetBoolPtr(&input.AutoApply, plan.AutoApply)
	flex.SetIfKnown(&input.Repository, plan.Repository)
	flex.SetIfKnown(&input.Branch, plan.Branch)
	flex.SetIfKnown(&input.FilePath, plan.FilePath)
	flex.SetIfKnown(&input.SourceType, plan.SourceType)
	flex.SetIfKnown(&input.SourceUUID, plan.SourceUUID)
	flex.SetIfKnown(&input.ServerUUID, plan.ServerUUID)
	flex.SetIfKnown(&input.DestinationUUID, plan.DestinationUUID)
	return input
}

func (r *linkRes) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state linkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.readInto(ctx, state.UUID.ValueString(), &state, &resp.State, &resp.Diagnostics)
}

func (r *linkRes) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state linkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	patch := client.UpdateProjectConfigLinkInput{
		AutoApply:       flex.BoolIfChanged(plan.AutoApply, state.AutoApply),
		ServerUUID:      flex.StringIfChanged(plan.ServerUUID, state.ServerUUID),
		DestinationUUID: flex.StringIfChanged(plan.DestinationUUID, state.DestinationUUID),
	}
	if patch.AutoApply != nil || patch.ServerUUID != nil || patch.DestinationUUID != nil {
		if _, err := r.client.UpdateProjectConfigLink(ctx, state.UUID.ValueString(), patch); err != nil {
			resp.Diagnostics.AddError("Error updating project config link", err.Error())
			return
		}
	}
	wasSuspended := !state.Suspended.IsNull() && !state.Suspended.IsUnknown() && state.Suspended.ValueBool()
	if err := r.syncSuspended(ctx, state.UUID.ValueString(), wasSuspended, plan.Suspended); err != nil {
		resp.Diagnostics.AddError("Error changing project config suspension", err.Error())
		return
	}
	r.readInto(ctx, state.UUID.ValueString(), &plan, &resp.State, &resp.Diagnostics)
}

func (r *linkRes) syncSuspended(ctx context.Context, uuid string, wasSuspended bool, want types.Bool) error {
	if want.IsNull() || want.IsUnknown() || want.ValueBool() == wasSuspended {
		return nil
	}
	if want.ValueBool() {
		_, err := r.client.SuspendProjectConfigLink(ctx, uuid)
		return err
	}
	_, err := r.client.ResumeProjectConfigLink(ctx, uuid, true)
	return err
}

func (r *linkRes) readInto(ctx context.Context, uuid string, model *linkModel, state *tfsdk.State, diags *diag.Diagnostics) {
	got, err := r.client.GetProjectConfigLink(ctx, uuid)
	if err != nil {
		if client.IsNotFound(err) {
			state.RemoveResource(ctx)
			return
		}
		diags.AddError("Error reading project config link", err.Error())
		return
	}
	flattenLink(ctx, got, model, diags)
	diags.Append(state.Set(ctx, model)...)
}

func (r *linkRes) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state linkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteProjectConfigLink(ctx, state.UUID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting project config link", fmt.Sprintf("link %s: %s", state.UUID.ValueString(), err))
	}
}

func (r *linkRes) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

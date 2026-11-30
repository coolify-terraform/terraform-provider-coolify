package application

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &dockerfileApplicationResource{}
	_ resource.ResourceWithConfigure   = &dockerfileApplicationResource{}
	_ resource.ResourceWithImportState = &dockerfileApplicationResource{}
	_ resource.ResourceWithModifyPlan  = &dockerfileApplicationResource{}
)

// dockerfileApplicationResource manages a Coolify application deployed from a Dockerfile.
type dockerfileApplicationResource struct {
	client *client.Client
}

type dockerfileApplicationResourceModel struct {
	applicationCommonModel
	GitRepository         types.String `tfsdk:"git_repository"`
	GitBranch             types.String `tfsdk:"git_branch"`
	BuildPack             types.String `tfsdk:"build_pack"`
	DockerfileLocation    types.String `tfsdk:"dockerfile_location"`
	BuildCommand          types.String `tfsdk:"build_command"`
	DockerfileTargetBuild types.String `tfsdk:"dockerfile_target_build"`
}

// NewDockerfileResource returns a new dockerfileApplicationResource instance.
func NewDockerfileResource() resource.Resource {
	return &dockerfileApplicationResource{}
}

func (r *dockerfileApplicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_dockerfile"
}

func (r *dockerfileApplicationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Coolify application deployed from a Dockerfile.",
		Attributes: CommonAppAttrs(ctx, map[string]schema.Attribute{
			"dockerfile_location": schema.StringAttribute{
				MarkdownDescription: "The Dockerfile content. The provider accepts plain text or pre-encoded base64; encoding is handled automatically. Despite the field name, this is not a file path. Changing this forces a new resource on Coolify older than v4.5.0. On Coolify >= v4.5.0, and when the provider has no version string, the provider updates the Dockerfile in place.",
				Required:            true,
			},
			"ports_exposes": schema.StringAttribute{
				MarkdownDescription: "The ports to expose, as a comma-separated list (e.g., `80` or `80,443`).",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^\d+(,\d+)*$`), "must be a comma-separated list of port numbers (e.g., \"80\" or \"80,443\")"),
				},
			},
			"install_command": schema.StringAttribute{
				MarkdownDescription: "The command to run during the install phase. Omitting the attribute later does not clear the stored command.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"build_command": schema.StringAttribute{
				MarkdownDescription: "The command to run during the build phase. Omitting the attribute later does not clear the stored command.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"start_command": schema.StringAttribute{
				MarkdownDescription: "The command to run to start the application. Omitting the attribute later does not clear the stored command.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dockerfile_target_build": schema.StringAttribute{
				MarkdownDescription: "The target stage for multi-stage Docker builds.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"git_repository": schema.StringAttribute{
				MarkdownDescription: "The Git repository URL. Read-only, set by the API.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"git_branch": schema.StringAttribute{
				MarkdownDescription: "The Git branch. Read-only, set by the API.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"build_pack": schema.StringAttribute{
				MarkdownDescription: "The build pack type. Read-only, set by the API.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		}),
	}
}

func (r *dockerfileApplicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *dockerfileApplicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var cfg dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnUnsupportedApplicationSettingsWrites(r.client, cfg.common(), &resp.Diagnostics)
	rejectGiteaAppUUID(cfg.GiteaAppUUID, &resp.Diagnostics)
	if req.State.Raw.IsNull() {
		return
	}
	var plan dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var state dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.DockerfileLocation.Equal(state.DockerfileLocation) {
		return
	}
	if r.client == nil || r.client.SupportsCoolify45() {
		return
	}
	resp.RequiresReplace = append(resp.RequiresReplace, path.Root("dockerfile_location"))
}

func (r *dockerfileApplicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_application_dockerfile"})

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	input := client.CreateDockerfileAppInput{
		ProjectUUID:        plan.ProjectUUID.ValueString(),
		ServerUUID:         plan.ServerUUID.ValueString(),
		DockerfileLocation: flex.EnsureBase64(plan.DockerfileLocation.ValueString()),
		PortsExposes:       plan.PortsExposes.ValueString(),
	}
	flex.SetIfKnown(&input.EnvironmentName, plan.EnvironmentName)
	flex.SetIfKnown(&input.EnvironmentUUID, plan.EnvironmentUUID)
	flex.SetIfKnown(&input.DestinationUUID, plan.DestinationUUID)
	flex.SetIfKnown(&input.Name, plan.Name)
	flex.SetIfKnown(&input.Description, plan.Description)
	flex.SetIfKnown(&input.Domains, plan.Domains)
	input.InstantDeploy = flex.BoolValueOrNull(plan.InstantDeploy)
	input.AutogenerateDomain = flex.BoolValueOrNull(plan.AutogenerateDomain)
	input.ForceDomainOverride = flex.BoolValueOrNull(plan.ForceDomainOverride)
	flex.SetIfKnown(&input.InstallCommand, plan.InstallCommand)
	flex.SetIfKnown(&input.BuildCommand, plan.BuildCommand)
	flex.SetIfKnown(&input.StartCommand, plan.StartCommand)

	created, err := r.client.CreateDockerfileApplication(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating dockerfile application",
			fmt.Sprintf("project %s, server %s: %s", plan.ProjectUUID.ValueString(), plan.ServerUUID.ValueString(), err))
		return
	}

	plan.UUID = types.StringValue(created.UUID)
	normalizeCommonAppCreateState(&plan.applicationCommonModel)
	flex.NormalizeUnknownString(&plan.GitRepository)
	flex.NormalizeUnknownString(&plan.GitBranch)
	flex.NormalizeUnknownString(&plan.BuildPack)
	flex.NormalizeUnknownString(&plan.BuildCommand)
	flex.NormalizeUnknownString(&plan.DockerfileTargetBuild)

	// Save partial state so the resource is tracked even if the read-back fails.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := postCreatePatchExtendedFields(ctx, r.client, created.UUID, plan.common()); err != nil {
		resp.Diagnostics.AddWarning(
			"Application extended fields were not updated",
			fmt.Sprintf("Coolify created application %s, but the post-create update failed: %s. Terraform kept the application. The next plan updates those fields in place.", created.UUID, err),
		)
		resp.Diagnostics.Append(markExtendedPatchPending(ctx, resp.Private)...)
		normalizeUnwrittenAppFields(plan.common())
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	app := readBackAfterCreate(ctx, r.client, created.UUID, resp)
	if app == nil {
		return
	}

	flattenDockerfileApplication(app, &plan, r.client)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_application_dockerfile", "uuid": created.UUID})
}

func (r *dockerfileApplicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	readApplication(ctx, r.client, "coolify_application_dockerfile", state.UUID.ValueString(), resp, func(app *client.Application) {
		flattenDockerfileApplication(app, &state, r.client)
		dropUnconfirmedExtendedFields(ctx, req.Private, state.common())
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	})
}

func (r *dockerfileApplicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_application_dockerfile", "uuid": plan.UUID.ValueString()})

	planFields := plan.common()
	stateFields := state.common()
	input := buildUpdateInput(planFields, stateFields)
	// The schema attribute is dockerfile_location, but the update JSON key
	// is dockerfile. Older Coolify rejects that key, so a content change
	// still replaces the resource there.
	input.DockerfileLocation = nil
	if (r.client == nil || r.client.SupportsCoolify45()) && !plan.DockerfileLocation.Equal(state.DockerfileLocation) {
		encoded := flex.EnsureBase64(plan.DockerfileLocation.ValueString())
		input.Dockerfile = &encoded
	}
	updateAndReadBack(ctx, r.client, resp, updateAndReadBackArgs{
		ForceDomainOverride: forceDomainOverrideConfigured(ctx, req.Config, &resp.Diagnostics),
		UUID:                plan.UUID.ValueString(),
		Input:               input,
		Flatten: func(app *client.Application) {
			flattenDockerfileApplication(app, &plan, r.client)
		},
		RedeployOnUpdate: plan.RedeployOnUpdate.ValueBool(),
		Plan:             planFields,
		State:            stateFields,
	})
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dockerfileApplicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dockerfileApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleteApplication(ctx, r.client, "coolify_application_dockerfile", state.UUID.ValueString(), state.DeleteBackups.ValueBool(), state.Timeouts, resp)
}

func (r *dockerfileApplicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importApplicationState(ctx, r.client, req, resp)
}

func (m *dockerfileApplicationResourceModel) common() commonAppFields {
	c := m.applicationCommonModel.common()
	c.GitRepository = &m.GitRepository
	c.GitBranch = &m.GitBranch
	c.BuildPack = &m.BuildPack
	c.DockerfileLocation = &m.DockerfileLocation
	c.BuildCommand = &m.BuildCommand
	c.DockerfileTargetBuild = &m.DockerfileTargetBuild
	return c
}

func flattenDockerfileApplication(app *client.Application, state *dockerfileApplicationResourceModel, c *client.Client) {
	// Save the user's dockerfile_location before the common flatten,
	// which may overwrite it with a stale value from the API's
	// dockerfile_location field. For dockerfile apps, the content
	// lives in the API's "dockerfile" field, not "dockerfile_location".
	savedDockerfileLocation := state.DockerfileLocation
	f := state.common()
	noteCoolifyVersion(&f, c)
	flattenApplicationCommon(app, f)
	// Preserve the user's value if it was set (normal CRUD flow).
	// On import, savedDockerfileLocation is null, so let the common
	// flatten's result stand (populated from app.DockerfileLocation).
	if !savedDockerfileLocation.IsNull() && !savedDockerfileLocation.IsUnknown() {
		state.DockerfileLocation = savedDockerfileLocation
	}
}

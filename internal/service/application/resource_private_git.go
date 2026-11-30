//nolint:dupl // github-app and private-git share CRUD shape; Create inputs differ
package application

import (
	"context"
	"fmt"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &privateGitApplicationResource{}
	_ resource.ResourceWithConfigure   = &privateGitApplicationResource{}
	_ resource.ResourceWithImportState = &privateGitApplicationResource{}
	_ resource.ResourceWithModifyPlan  = &privateGitApplicationResource{}
)

// privateGitApplicationResource manages a Coolify application deployed from a private Git repository.
type privateGitApplicationResource struct {
	client *client.Client
}

type privateGitApplicationResourceModel struct {
	applicationCommonModel
	GitRepository                   types.String `tfsdk:"git_repository"`
	GitBranch                       types.String `tfsdk:"git_branch"`
	PrivateKeyUUID                  types.String `tfsdk:"private_key_uuid"`
	BuildPack                       types.String `tfsdk:"build_pack"`
	DockerfileLocation              types.String `tfsdk:"dockerfile_location"`
	DockerComposeLocation           types.String `tfsdk:"docker_compose_location"`
	DockerComposeCustomStartCommand types.String `tfsdk:"docker_compose_custom_start_command"`
	DockerComposeCustomBuildCommand types.String `tfsdk:"docker_compose_custom_build_command"`
	DockerfileTargetBuild           types.String `tfsdk:"dockerfile_target_build"`
	BuildCommand                    types.String `tfsdk:"build_command"`
}

// NewPrivateGitResource returns a new privateGitApplicationResource instance.
func NewPrivateGitResource() resource.Resource {
	return &privateGitApplicationResource{}
}

func (r *privateGitApplicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_private_git"
}

func (r *privateGitApplicationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Coolify application deployed from a private Git repository using a deploy key.",
		Attributes: gitAppAttrs(ctx, "The Git SSH URL for the private repository (e.g., `git@github.com:org/repo.git`).", map[string]schema.Attribute{
			"private_key_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the SSH private key used for Git clone authentication. Changing this forces a new resource.",
				Required:            true,
				Validators:          []validator.String{validate.UUID()},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		}),
	}
}

func (r *privateGitApplicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *privateGitApplicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var cfg privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnUnsupportedApplicationSettingsWrites(r.client, cfg.common(), &resp.Diagnostics)
	rejectGiteaAppUUID(cfg.GiteaAppUUID, &resp.Diagnostics)
}

//nolint:dupl // Create methods differ by input struct type and API call
func (r *privateGitApplicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_application_private_git"})

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	input := client.CreatePrivateGitAppInput{
		ProjectUUID:    plan.ProjectUUID.ValueString(),
		ServerUUID:     plan.ServerUUID.ValueString(),
		GitRepository:  plan.GitRepository.ValueString(),
		BuildPack:      plan.BuildPack.ValueString(),
		PortsExposes:   plan.PortsExposes.ValueString(),
		PrivateKeyUUID: plan.PrivateKeyUUID.ValueString(),
	}
	flex.SetIfKnown(&input.EnvironmentName, plan.EnvironmentName)
	flex.SetIfKnown(&input.EnvironmentUUID, plan.EnvironmentUUID)
	flex.SetIfKnown(&input.DestinationUUID, plan.DestinationUUID)
	flex.SetIfKnown(&input.GitBranch, plan.GitBranch)
	flex.SetIfKnown(&input.Name, plan.Name)
	flex.SetIfKnown(&input.Description, plan.Description)
	flex.SetIfKnown(&input.Domains, plan.Domains)
	input.InstantDeploy = flex.BoolValueOrNull(plan.InstantDeploy)
	input.AutogenerateDomain = flex.BoolValueOrNull(plan.AutogenerateDomain)
	input.ForceDomainOverride = flex.BoolValueOrNull(plan.ForceDomainOverride)
	flex.SetIfKnown(&input.DockerfileLocation, plan.DockerfileLocation)
	flex.SetIfKnown(&input.DockerComposeLocation, plan.DockerComposeLocation)
	flex.SetIfKnown(&input.DockerComposeCustomStartCommand, plan.DockerComposeCustomStartCommand)
	flex.SetIfKnown(&input.DockerComposeCustomBuildCommand, plan.DockerComposeCustomBuildCommand)
	if !plan.Dockerfile.IsNull() && !plan.Dockerfile.IsUnknown() {
		if df := plan.Dockerfile.ValueString(); df != "" {
			input.Dockerfile = flex.EnsureBase64(df)
		}
	}
	flex.SetIfKnown(&input.InstallCommand, plan.InstallCommand)
	flex.SetIfKnown(&input.BuildCommand, plan.BuildCommand)
	flex.SetIfKnown(&input.StartCommand, plan.StartCommand)

	created, err := r.client.CreatePrivateGitApplication(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating private git application",
			fmt.Sprintf("project %s, server %s: %s", plan.ProjectUUID.ValueString(), plan.ServerUUID.ValueString(), err))
		return
	}

	plan.UUID = types.StringValue(created.UUID)
	normalizeCommonAppCreateState(&plan.applicationCommonModel)
	flex.NormalizeUnknownString(&plan.GitBranch)
	flex.NormalizeUnknownString(&plan.BuildCommand)
	flex.NormalizeUnknownString(&plan.DockerComposeCustomBuildCommand)
	flex.NormalizeUnknownString(&plan.DockerComposeCustomStartCommand)
	flex.NormalizeUnknownString(&plan.DockerComposeLocation)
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

	flattenPrivateGitApplication(app, &plan, r.client)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_application_private_git", "uuid": created.UUID})
}

func (r *privateGitApplicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	readApplication(ctx, r.client, "coolify_application_private_git", state.UUID.ValueString(), resp, func(app *client.Application) {
		flattenPrivateGitApplication(app, &state, r.client)
		dropUnconfirmedExtendedFields(ctx, req.Private, state.common())
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	})
}

func (r *privateGitApplicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_application_private_git", "uuid": plan.UUID.ValueString()})

	planFields := plan.common()
	stateFields := state.common()
	input := buildUpdateInput(planFields, stateFields)
	updateAndReadBack(ctx, r.client, resp, updateAndReadBackArgs{
		ForceDomainOverride: forceDomainOverrideConfigured(ctx, req.Config, &resp.Diagnostics),
		UUID:                plan.UUID.ValueString(),
		Input:               input,
		Flatten: func(app *client.Application) {
			flattenPrivateGitApplication(app, &plan, r.client)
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

func (r *privateGitApplicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state privateGitApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleteApplication(ctx, r.client, "coolify_application_private_git", state.UUID.ValueString(), state.DeleteBackups.ValueBool(), state.Timeouts, resp)
}

func (r *privateGitApplicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importApplicationState(ctx, r.client, req, resp)
}

func (m *privateGitApplicationResourceModel) common() commonAppFields {
	c := m.applicationCommonModel.common()
	c.GitRepository = &m.GitRepository
	c.GitBranch = &m.GitBranch
	c.BuildPack = &m.BuildPack
	c.DockerfileLocation = &m.DockerfileLocation
	c.DockerComposeLocation = &m.DockerComposeLocation
	c.DockerComposeCustomStartCommand = &m.DockerComposeCustomStartCommand
	c.DockerComposeCustomBuildCommand = &m.DockerComposeCustomBuildCommand
	c.DockerfileTargetBuild = &m.DockerfileTargetBuild
	c.BuildCommand = &m.BuildCommand
	return c
}

func flattenPrivateGitApplication(app *client.Application, state *privateGitApplicationResourceModel, c *client.Client) {
	f := state.common()
	noteCoolifyVersion(&f, c)
	flattenApplicationCommon(app, f)
	if app.PrivateKeyUUID != "" {
		state.PrivateKeyUUID = types.StringValue(app.PrivateKeyUUID)
	}
}

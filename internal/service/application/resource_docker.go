package application

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
	_ resource.Resource                = &dockerImageApplicationResource{}
	_ resource.ResourceWithConfigure   = &dockerImageApplicationResource{}
	_ resource.ResourceWithImportState = &dockerImageApplicationResource{}
	_ resource.ResourceWithModifyPlan  = &dockerImageApplicationResource{}
)

// dockerImageApplicationResource manages a Coolify application deployed from a Docker image.
type dockerImageApplicationResource struct {
	client *client.Client
}

type dockerImageApplicationResourceModel struct {
	applicationCommonModel
	DockerImage types.String `tfsdk:"docker_image"`
}

// NewDockerResource returns a new dockerImageApplicationResource instance.
func NewDockerResource() resource.Resource {
	return &dockerImageApplicationResource{}
}

func (r *dockerImageApplicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_docker_image"
}

func (r *dockerImageApplicationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Coolify application deployed from a Docker image.",
		Attributes: CommonAppAttrs(ctx, map[string]schema.Attribute{
			"docker_image": schema.StringAttribute{
				MarkdownDescription: "The Docker image to deploy (e.g., `nginx:latest`, `ghcr.io/org/app:v1`). Note: Coolify strips image tags internally (e.g., `redis:7-alpine` is stored as `redis`). The provider preserves your configured value.",
				Required:            true,
			},
			"ports_exposes": schema.StringAttribute{
				MarkdownDescription: "The ports to expose, as a comma-separated list (e.g., `80` or `80,443`). Omit the attribute or set it to `\"\"` for a zero-port app (no ports exposed); both are stored as null on the Coolify side. Creating a zero-port app requires Coolify v4.1.2 or later, and clearing a stored value requires v4.3.15 or later. Note: Coolify may override this value internally; the provider preserves your configured value.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^$|^\d+(,\d+)*$`), "must be empty or a comma-separated list of port numbers (e.g., \"80\" or \"80,443\")"),
				},
			},
			"install_command": schema.StringAttribute{
				MarkdownDescription: "The command to run during the install phase. Omitting the attribute later does not clear the stored command.",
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
		}),
	}
}

func (r *dockerImageApplicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *dockerImageApplicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var cfg dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnUnsupportedApplicationSettingsWrites(r.client, cfg.common(), &resp.Diagnostics)
	rejectGiteaAppUUID(cfg.GiteaAppUUID, &resp.Diagnostics)

	isCreate := req.State.Raw.IsNull()
	var state dockerImageApplicationResourceModel
	if !isCreate {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	rejectZeroPortsExposes(r.client, &cfg.PortsExposes, &state.PortsExposes, isCreate, &resp.Diagnostics)
}

// rejectZeroPortsExposes reports a plan error when the plan sets a zero-port
// app (ports_exposes null or "") on a Coolify that rejects it. Creating a
// zero-port docker image app needs v4.1.2; clearing a stored value (PATCH
// null) needs v4.3.15.
func rejectZeroPortsExposes(c *client.Client, plan, state *types.String, isCreate bool, diags *diag.Diagnostics) {
	if c == nil || diags == nil || plan == nil {
		return
	}
	// ValueString() is "" for unknown, so portsExposesZero would treat a
	// port that Terraform has not learned yet as a zero-port plan.
	if plan.IsUnknown() {
		return
	}
	if !portsExposesZero(*plan) {
		return
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	if isCreate {
		if c.SupportsPortsExposesCreate() {
			return
		}
		diags.AddAttributeError(
			path.Root("ports_exposes"),
			"Zero-port apps need a newer Coolify",
			fmt.Sprintf("This Coolify instance (%s) is older than v4.1.2, which is required to create a docker image application without ports_exposes. Upgrade Coolify to v4.1.2 or later, or set ports_exposes to a port list.", ver),
		)
		return
	}
	// Update: only a clear (state had a value, plan is zero) is gated.
	// This is exactly the transition set that sends an explicit null.
	if portsExposesZero(*state) {
		return
	}
	if c.SupportsPortsExposesClear() {
		return
	}
	diags.AddAttributeError(
		path.Root("ports_exposes"),
		"Clearing ports_exposes needs a newer Coolify",
		fmt.Sprintf("This Coolify instance (%s) is older than v4.3.15, which is required to clear a stored ports_exposes value. Upgrade Coolify to v4.3.15 or later, or keep ports_exposes set to a port list.", ver),
	)
}

func (r *dockerImageApplicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_application_docker_image"})

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	input := client.CreateDockerImageAppInput{
		ProjectUUID:  plan.ProjectUUID.ValueString(),
		ServerUUID:   plan.ServerUUID.ValueString(),
		DockerImage:  plan.DockerImage.ValueString(),
		PortsExposes: plan.PortsExposes.ValueString(),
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
	flex.SetIfKnown(&input.StartCommand, plan.StartCommand)

	created, err := r.client.CreateDockerImageApplication(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating docker image application",
			fmt.Sprintf("project %s, server %s: %s", plan.ProjectUUID.ValueString(), plan.ServerUUID.ValueString(), err))
		return
	}

	plan.UUID = types.StringValue(created.UUID)
	normalizeCommonAppCreateState(&plan.applicationCommonModel)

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

	flattenDockerImageApplication(app, &plan, r.client)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_application_docker_image", "uuid": created.UUID})
}

func (r *dockerImageApplicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	readApplication(ctx, r.client, "coolify_application_docker_image", state.UUID.ValueString(), resp, func(app *client.Application) {
		flattenDockerImageApplication(app, &state, r.client)
		dropUnconfirmedExtendedFields(ctx, req.Private, state.common())
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	})
}

func (r *dockerImageApplicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_application_docker_image", "uuid": plan.UUID.ValueString()})

	planFields := plan.common()
	stateFields := state.common()
	input := buildUpdateInput(planFields, stateFields)
	if changed := flex.StringIfChanged(plan.DockerImage, state.DockerImage); changed != nil {
		name, tag := splitDockerImage(plan.DockerImage.ValueString())
		input.DockerRegistryImageName = &name
		// Optional docker_registry_image_tag: leave buildUpdateInput alone
		// (changed value already set, unchanged stays nil so PATCH keeps it).
		explicitTag := !plan.DockerRegistryImageTag.IsNull() &&
			!plan.DockerRegistryImageTag.IsUnknown() &&
			plan.DockerRegistryImageTag.ValueString() != ""
		if !explicitTag && input.DockerRegistryImageTag == nil {
			if tag == "" {
				tag = "latest"
			}
			input.DockerRegistryImageTag = &tag
		}
	}

	dockerImageChanged := plan.DockerImage.ValueString() != state.DockerImage.ValueString()
	updateAndReadBack(ctx, r.client, resp, updateAndReadBackArgs{
		ForceDomainOverride: forceDomainOverrideConfigured(ctx, req.Config, &resp.Diagnostics),
		UUID:                plan.UUID.ValueString(),
		Input:               input,
		Flatten: func(app *client.Application) {
			flattenDockerImageApplication(app, &plan, r.client)
		},
		RedeployOnUpdate:    plan.RedeployOnUpdate.ValueBool(),
		Plan:                planFields,
		State:               stateFields,
		TypeSpecificChanged: dockerImageChanged,
	})
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dockerImageApplicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dockerImageApplicationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleteApplication(ctx, r.client, "coolify_application_docker_image", state.UUID.ValueString(), state.DeleteBackups.ValueBool(), state.Timeouts, resp)
}

func (r *dockerImageApplicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importApplicationState(ctx, r.client, req, resp)
}

func (m *dockerImageApplicationResourceModel) common() commonAppFields {
	return m.applicationCommonModel.common()
}

// dockerImageNameHasEmbeddedTag reports whether s looks like image:tag
// rather than registry:port/name. Coolify update validation
// (dockerImageNameRules / DOCKER_IMAGE_NAME_PATTERN) rejects a tag in
// docker_registry_image_name. Create still accepts image:tag via
// DockerImageFormat.
func dockerImageNameHasEmbeddedTag(s string) bool {
	i := strings.LastIndex(s, ":")
	return i >= 0 && !strings.Contains(s[i+1:], "/")
}

// splitDockerImage splits "repo/image:tag" into name and tag. Coolify stores
// the tag in a separate docker_registry_image_tag field and rejects a tag
// embedded in docker_registry_image_name when updating an application.
func splitDockerImage(image string) (string, string) {
	if dockerImageNameHasEmbeddedTag(image) {
		i := strings.LastIndex(image, ":")
		return image[:i], image[i+1:]
	}
	return image, ""
}

// flattenDockerImageApplication copies API fields into the Terraform state model.
func flattenDockerImageApplication(app *client.Application, state *dockerImageApplicationResourceModel, c *client.Client) {
	f := state.common()
	noteCoolifyVersion(&f, c)
	flattenApplicationCommon(app, f)
	// Coolify may strip the tag from Docker image names (e.g.
	// "redis:7-alpine" becomes "redis"). Preserve the user's original value
	// if the API value matches the image name without the tag.
	if prior := state.DockerImage; !prior.IsNull() && !prior.IsUnknown() {
		priorVal := prior.ValueString()
		apiVal := app.DockerRegistryImageName
		if priorVal == apiVal || strings.SplitN(priorVal, ":", 2)[0] == apiVal {
			// keep existing state value (user's image:tag is preserved)
		} else {
			state.DockerImage = types.StringValue(apiVal)
		}
	} else {
		// On import there is no prior state. Store the API value as-is;
		// if the tag was stripped, the user will see a diff on the next
		// plan and the update will re-set the image. We cannot reconstruct
		// the original tag from the stripped name alone.
		state.DockerImage = types.StringValue(app.DockerRegistryImageName)
	}
}

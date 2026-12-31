package deployment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = (*deploymentResource)(nil)
	_ resource.ResourceWithConfigure   = (*deploymentResource)(nil)
	_ resource.ResourceWithImportState = (*deploymentResource)(nil)

	// pollInterval is the delay between deployment status polls.
	// Override via SetPollIntervalForTest in export_test.go.
	pollInterval = 5 * time.Second
)

// deploymentResource triggers a deployment for a Coolify application.
type deploymentResource struct {
	client *client.Client
}

// deploymentResourceModel maps the resource schema data.
type deploymentResourceModel struct {
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
	ApplicationUUID   types.String   `tfsdk:"application_uuid"`
	UUID              types.String   `tfsdk:"uuid"`
	Status            types.String   `tfsdk:"status"`
	WaitForCompletion types.Bool     `tfsdk:"wait_for_completion"`
	CancelPrevious    types.String   `tfsdk:"cancel_previous"`
	Triggers          types.Map      `tfsdk:"triggers"`
}

// NewResource returns a new deployment resource instance.
func NewResource() resource.Resource {
	return &deploymentResource{}
}

func (r *deploymentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment"
}

func (r *deploymentResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Triggers a Coolify application deployment (`POST /api/v1/deploy?uuid=`). " +
			"Use this to bring up a newly created application in the same apply as the application resource. " +
			"If Coolify already queued a deploy (`instant_deploy = true`), this resource adopts that deployment UUID instead of failing. " +
			"Changing the triggers map forces a new deployment. " +
			"Destroy cancels a queued or in-progress deployment (`POST /deployments/{uuid}/cancel`). " +
			"A deployment that has already finished, failed, been cancelled, or skipped stays in Coolify and is only removed from Terraform state. " +
			"Coolify 4.1.2 marks the deployment cancelled and then returns HTTP 500 (`Undefined variable $application`). Destroy still removes the resource from state. " +
			"Coolify deletes deployment rows after 60 days (`cleanup:database`, no `--keep-days`). A missing row stays in state and does not deploy again. Change `triggers`, or taint the resource, to deploy again.",
		Attributes: map[string]schema.Attribute{
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true}),
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the application to deploy.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the deployment.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "The current status of the deployment. Possible values: `queued`, `in_progress`, `finished`, `failed`, `cancelled-by-user`, `skipped`. The deployment may still be `in_progress` when `terraform apply` completes. After the row is gone, the attribute stays at the last value stored in state.",
				Computed:            true,
			},
			"wait_for_completion": schema.BoolAttribute{
				MarkdownDescription: "When `true`, the resource waits until the deployment reaches a final status. `finished` succeeds. `failed`, `error`, `cancelled-by-user`, and `skipped` fail the apply. The default create timeout is 10 minutes; for long-running builds, increase it with `timeouts { create = \"30m\" }`. Default `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"cancel_previous": schema.StringAttribute{
				MarkdownDescription: "Cancel older webhook, API, and MCP deployments of this application on the same pull request and server. " +
					"`queued` cancels deployments waiting in the queue. `building` also stops deployments that are still building. " +
					"A deployment that has already started replacing containers finishes. Manual, restart, and rollback deployments are not cancelled. " +
					"`none` leaves them running. Requires Coolify >= v4.7.0. Changing this starts a new deployment.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{stringvalidator.OneOf("none", "queued", "building")},
			},
			"triggers": schema.MapAttribute{
				MarkdownDescription: "An arbitrary map of values that, when changed, triggers a new deployment.",
				Optional:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *deploymentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *deploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan deploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_deployment"})

	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	appUUID := plan.ApplicationUUID.ValueString()
	cancelPrevious := ""
	if !plan.CancelPrevious.IsNull() && !plan.CancelPrevious.IsUnknown() {
		cancelPrevious = plan.CancelPrevious.ValueString()
	}
	if cancelPrevious != "" && cancelPrevious != "none" && (r.client == nil || !r.client.SupportsCoolify47()) {
		ver := "unknown"
		if r.client != nil && r.client.CoolifyVersion != "" {
			ver = r.client.CoolifyVersion
		}
		resp.Diagnostics.AddAttributeError(
			path.Root("cancel_previous"),
			"Coolify version cannot cancel previous deployments",
			fmt.Sprintf("This Coolify instance (%s) does not accept cancel_previous (added in Coolify v4.7.0). Remove cancel_previous or set it to none.", ver),
		)
		return
	}
	result, err := r.client.DeployApplicationCancelPrevious(ctx, appUUID, cancelPrevious)
	if err != nil {
		resp.Diagnostics.AddError("Error triggering deployment", fmt.Sprintf("Could not deploy application %s: %s", appUUID, err))
		return
	}

	depUUID, err := resolveDeploymentUUID(ctx, r.client, appUUID, result.DeploymentUUID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving deployment UUID",
			fmt.Sprintf("Application %s: %s", appUUID, err))
		return
	}
	if depUUID == "" {
		resp.Diagnostics.AddError("Deployment triggered but no UUID returned",
			fmt.Sprintf("Application %s deploy was accepted but Coolify did not return a deployment UUID and no queued or recent deployment was found. Check the Coolify UI for the deployment status.", appUUID))
		return
	}

	plan.UUID = types.StringValue(depUUID)

	// Read back the deployment status.
	dep, err := r.client.GetDeployment(ctx, depUUID)
	if err != nil {
		resp.Diagnostics.AddWarning("Could not read deployment status", fmt.Sprintf("Deployment was triggered but status could not be read: %s. Defaulting to 'queued'.", err))
		plan.Status = types.StringValue("queued")
	} else {
		plan.Status = types.StringValue(dep.Status)
	}

	// Save partial state so the deployment is tracked.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_deployment", "uuid": depUUID})

	if plan.WaitForCompletion.ValueBool() {
		r.pollDeployment(ctx, depUUID, &plan, resp)
	}
}

// resolveDeploymentUUID prefers the UUID from POST /deploy when GET
// confirms it exists. Coolify skip can return a never-persisted id; on
// GET 404 or any other GET failure, adopt a queued/in-progress (or
// newest) app deployment when the list has one. Keep the POST UUID only
// when the list is empty or the list call fails.
func resolveDeploymentUUID(ctx context.Context, c *client.Client, appUUID, fromAPI string) (string, error) {
	if fromAPI != "" {
		if _, err := c.GetDeployment(ctx, fromAPI); err == nil {
			return fromAPI, nil
		}
	}
	latest, err := c.LatestApplicationDeploymentUUID(ctx, appUUID)
	if err != nil {
		if fromAPI != "" {
			return fromAPI, nil
		}
		return "", err
	}
	if latest != "" {
		return latest, nil
	}
	return fromAPI, nil
}

func (r *deploymentResource) pollDeployment(ctx context.Context, uuid string, plan *deploymentResourceModel, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "waiting for deployment completion", map[string]interface{}{"uuid": uuid})
	for {
		select {
		case <-ctx.Done():
			resp.Diagnostics.AddError("Deployment timed out", fmt.Sprintf("Deployment %s did not complete within the configured timeout. Last status: %s", uuid, plan.Status.ValueString()))
			return
		case <-time.After(pollInterval):
		}
		dep, err := r.client.GetDeployment(ctx, uuid)
		if err != nil {
			// If the context expired mid-request, treat it as a timeout
			// rather than a generic polling error (race between select cases).
			if ctx.Err() != nil {
				resp.Diagnostics.AddError("Deployment timed out", fmt.Sprintf("Deployment %s did not complete within the configured timeout. Last status: %s", uuid, plan.Status.ValueString()))
				return
			}
			resp.Diagnostics.AddError("Error polling deployment", fmt.Sprintf("Could not read deployment %s: %s", uuid, err))
			return
		}
		plan.Status = types.StringValue(dep.Status)
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		done, failed := deploymentPollResult(dep.Status)
		if !done {
			continue
		}
		if failed {
			// Do not append FormatLogs: Coolify only returns logs when the
			// token can read sensitive fields, and those lines often include
			// git tokens and docker login credentials.
			resp.Diagnostics.AddError("Deployment failed",
				fmt.Sprintf("Deployment %s ended with status '%s'. Check the Coolify UI (application > Deployments) for details.", uuid, dep.Status))
		}
		return
	}
}

// deploymentPollResult reports whether Coolify has stopped this deployment.
// cancelled-by-user and skipped are final. Waiting for finished would hold
// the apply until the create timeout.
func deploymentPollResult(status string) (done, failed bool) {
	switch status {
	case "finished":
		return true, false
	case "failed", "error", "cancelled-by-user", "skipped":
		return true, true
	default:
		return false, false
	}
}

func (r *deploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state deploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_deployment", "uuid": state.UUID.ValueString()})

	dep, err := r.client.GetDeployment(ctx, state.UUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			// Coolify deletes application_deployment_queues rows after 60 days
			// with no status filter. A missing row is retention, not drift.
			// RemoveResource would plan a create and POST /deploy again.
			tflog.Warn(ctx, "deployment record is gone, keeping state", map[string]interface{}{
				"resource_type": "coolify_deployment",
				"uuid":          state.UUID.ValueString(),
				"status":        state.Status.ValueString(),
			})
			return
		}
		resp.Diagnostics.AddError("Error reading deployment", fmt.Sprintf("Could not read deployment %s: %s", state.UUID.ValueString(), err))
		return
	}

	state.Status = types.StringValue(dep.Status)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *deploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Only local-behavior attributes (wait_for_completion) can trigger an
	// Update; triggers uses RequiresReplace. No API call is needed.
	var plan, state deploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Preserve computed fields from current state.
	plan.Status = state.Status
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *deploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state deploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	uuid := state.UUID.ValueString()
	if uuid == "" {
		return
	}
	if err := r.cancelRunningDeployment(ctx, uuid); err != nil {
		resp.Diagnostics.AddError(
			"Error cancelling deployment",
			fmt.Sprintf("Could not cancel deployment %s: %s", uuid, err),
		)
	}
}

// cancelRunningDeployment stops a deployment that is still queued or
// in progress. A finished record is left in Coolify. The route requires
// the deploy ability, so a read-only token can still drop a finished
// deployment from state. A 400 from cancel covers the race where the
// deployment finishes between the read and the cancel.
func (r *deploymentResource) cancelRunningDeployment(ctx context.Context, uuid string) error {
	dep, err := r.client.GetDeployment(ctx, uuid)
	if err != nil {
		if client.IsNotFound(err) {
			return nil
		}
		return err
	}
	if dep.Status != "queued" && dep.Status != "in_progress" {
		return nil
	}
	tflog.Debug(ctx, "cancelling deployment", map[string]interface{}{"uuid": uuid, "status": dep.Status})
	err = r.client.CancelDeployment(ctx, uuid)
	if err != nil && !deploymentCancelDone(err) {
		return err
	}
	return nil
}

// deploymentCancelDone reports that Coolify has nothing left to stop.
// A 404 means the record is already gone. The 400 "cannot be cancelled"
// body means the deployment already finished, failed, or was cancelled.
// Coolify 4.1.2 updates the row to cancelled-by-user and then auditLog
// reads an undefined $application, so the API returns 500 after the cancel.
func deploymentCancelDone(err error) bool {
	return client.IsNotFound(err) ||
		client.APIMessageContains(err, "cannot be cancelled") ||
		client.APIMessageContains(err, "Undefined variable $application")
}

func (r *deploymentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, ":", 2)
	if len(parts) != 2 {
		resp.Diagnostics.AddError(
			"Invalid import ID format",
			`Expected "application_uuid:deployment_uuid".`,
		)
		return
	}
	if err := validate.ImportUUID(parts[0]); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("application UUID segment: %s", err))
		return
	}
	if err := validate.ImportUUID(parts[1]); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("deployment UUID segment: %s", err))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_uuid"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid"), parts[1])...)
}

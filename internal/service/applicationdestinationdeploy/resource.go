package applicationdestinationdeploy

import (
	"context"
	"fmt"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const typeName = "coolify_application_destination_deploy"

var (
	_ resource.Resource                = (*res)(nil)
	_ resource.ResourceWithConfigure   = (*res)(nil)
	_ resource.ResourceWithImportState = (*res)(nil)
)

type res struct{ client *client.Client }

type model struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	DestinationUUID types.String `tfsdk:"destination_uuid"`
	Force           types.Bool   `tfsdk:"force"`
	Triggers        types.Map    `tfsdk:"triggers"`
	Message         types.String `tfsdk:"message"`
	DeploymentUUID  types.String `tfsdk:"deployment_uuid"`
}

func NewResource() resource.Resource { return &res{} }

func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_destination_deploy"
}

func (r *res) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Queues a deployment of one application to one destination. Requires Coolify >= v4.8.0 and the deploy ability. The destination must already be the primary destination or an attached extra destination. Destroy does not stop the deployment. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the application.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          []validator.String{validate.UUID()},
			},
			"destination_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the destination to deploy.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          []validator.String{validate.UUID()},
			},
			"force": schema.BoolAttribute{
				MarkdownDescription: "When true, Coolify rebuilds the image. Omit it to deploy without a forced rebuild.",
				Optional:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"triggers": schema.MapAttribute{
				MarkdownDescription: "Values that, when changed, queue the deployment again.",
				Optional:            true,
				ElementType:         types.StringType,
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"message":         schema.StringAttribute{MarkdownDescription: "Message returned by Coolify.", Computed: true},
			"deployment_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the queued deployment.", Computed: true},
		},
	}
}

func (r *res) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *res) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var input client.DestinationDeployInput
	flex.SetBoolPtr(&input.Force, plan.Force)
	appUUID := plan.ApplicationUUID.ValueString()
	destUUID := plan.DestinationUUID.ValueString()
	tflog.Debug(ctx, "deploying application destination", map[string]any{"application_uuid": appUUID, "destination_uuid": destUUID})
	result, err := r.client.DeployApplicationDestination(ctx, appUUID, destUUID, input)
	if err != nil {
		resp.Diagnostics.AddError("Error deploying application destination", fmt.Sprintf("application %s destination %s: %s", appUUID, destUUID, err))
		return
	}
	plan.Message = types.StringValue(result.Message)
	plan.DeploymentUUID = types.StringValue(result.DeploymentUUID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *res) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	oneshot.Read(ctx, req, resp)
}
func (r *res) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	oneshot.Update(typeName, resp)
}
func (r *res) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	oneshot.Delete(ctx, req, resp)
}
func (r *res) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	oneshot.Import(typeName, resp)
}

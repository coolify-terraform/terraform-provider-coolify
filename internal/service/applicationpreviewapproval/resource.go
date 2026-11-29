package applicationpreviewapproval

import (
	"context"
	"fmt"
	"regexp"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const typeName = "coolify_application_preview_approval"

var commitPattern = regexp.MustCompile(`^([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

var (
	_ resource.Resource                = (*res)(nil)
	_ resource.ResourceWithConfigure   = (*res)(nil)
	_ resource.ResourceWithImportState = (*res)(nil)
)

type res struct{ client *client.Client }

type model struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	PullRequestID   types.Int64  `tfsdk:"pull_request_id"`
	Commit          types.String `tfsdk:"commit"`
	Triggers        types.Map    `tfsdk:"triggers"`
	Message         types.String `tfsdk:"message"`
	DeploymentUUID  types.String `tfsdk:"deployment_uuid"`
}

func NewResource() resource.Resource { return &res{} }

func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_preview_approval"
}

func (r *res) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Approves one commit for an application preview. Requires Coolify >= v4.8.0. The commit must be the full SHA the preview is waiting on. Destroy does not revoke the approval. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the application.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          []validator.String{validate.UUID()},
			},
			"pull_request_id": schema.Int64Attribute{
				MarkdownDescription: "Pull request id of the preview.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
				Validators:          []validator.Int64{int64validator.Between(1, 2147483647)},
			},
			"commit": schema.StringAttribute{
				MarkdownDescription: "Full 40 or 64 character SHA of the reviewed commit.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          []validator.String{stringvalidator.RegexMatches(commitPattern, "must be a 40 or 64 character hexadecimal SHA")},
			},
			"triggers": schema.MapAttribute{
				MarkdownDescription: "Values that, when changed, send the approval again.",
				Optional:            true,
				ElementType:         types.StringType,
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"message": schema.StringAttribute{MarkdownDescription: "Message returned by Coolify.", Computed: true},
			"deployment_uuid": schema.StringAttribute{
				MarkdownDescription: "Deployment UUID when Coolify queued a preview deployment. Empty when no deployment was queued.",
				Computed:            true,
			},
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
	appUUID := plan.ApplicationUUID.ValueString()
	pr := plan.PullRequestID.ValueInt64()
	tflog.Debug(ctx, "approving application preview", map[string]any{"application_uuid": appUUID, "pull_request_id": pr})
	result, err := r.client.ApproveApplicationPreview(ctx, appUUID, pr, plan.Commit.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error approving application preview", fmt.Sprintf("application %s pull request %d: %s", appUUID, pr, err))
		return
	}
	plan.Message = types.StringValue(result.Message)
	if result.DeploymentUUID != nil && *result.DeploymentUUID != "" {
		plan.DeploymentUUID = types.StringValue(*result.DeploymentUUID)
	} else {
		plan.DeploymentUUID = types.StringValue("")
	}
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

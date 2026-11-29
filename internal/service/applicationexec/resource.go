package applicationexec

import (
	"context"
	"fmt"
	"strings"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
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

const typeName = "coolify_application_exec"

var (
	_ resource.Resource                = (*res)(nil)
	_ resource.ResourceWithConfigure   = (*res)(nil)
	_ resource.ResourceWithImportState = (*res)(nil)
)

type res struct{ client *client.Client }

type model struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	Command         types.String `tfsdk:"command"`
	Timeout         types.Int64  `tfsdk:"timeout"`
	Container       types.String `tfsdk:"container"`
	ServerUUID      types.String `tfsdk:"server_uuid"`
	PullRequestID   types.Int64  `tfsdk:"pull_request_id"`
	Triggers        types.Map    `tfsdk:"triggers"`
	ExitCode        types.Int64  `tfsdk:"exit_code"`
	Stdout          types.String `tfsdk:"stdout"`
	Stderr          types.String `tfsdk:"stderr"`
}

func NewResource() resource.Resource { return &res{} }

func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_exec"
}

func (r *res) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Runs one command in a Coolify application container. Requires Coolify >= v4.8.0 and a token with the terminal ability. Destroy does not undo the command. Changing any argument runs the command again. Import is not supported.",
		Attributes:          execAttrs(),
	}
}

func execAttrs() map[string]schema.Attribute {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	return map[string]schema.Attribute{
		"application_uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the application.",
			Required:            true,
			PlanModifiers:       replace,
			Validators:          []validator.String{validate.UUID()},
		},
		"command": schema.StringAttribute{
			MarkdownDescription: "Command to run. At most 20000 characters, with no null bytes.",
			Required:            true,
			PlanModifiers:       replace,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 20000)},
		},
		"timeout": schema.Int64Attribute{
			MarkdownDescription: "Seconds before Coolify stops the command. Coolify allows 1 to 10. Omit it to use the server default.",
			Optional:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			Validators:          []validator.Int64{int64validator.Between(1, 10)},
		},
		"container": schema.StringAttribute{
			MarkdownDescription: "Container name. Required when more than one container is running.",
			Optional:            true,
			PlanModifiers:       replace,
			Validators:          []validator.String{stringvalidator.LengthAtMost(255)},
		},
		"server_uuid": schema.StringAttribute{
			MarkdownDescription: "Server UUID. Required when the same container name is running on more than one server.",
			Optional:            true,
			PlanModifiers:       replace,
			Validators:          []validator.String{validate.UUID()},
		},
		"pull_request_id": schema.Int64Attribute{
			MarkdownDescription: "Preview pull request id. Omit it to target the running application, not a preview.",
			Optional:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			Validators:          []validator.Int64{int64validator.Between(0, 2147483647)},
		},
		"triggers": schema.MapAttribute{
			MarkdownDescription: "Values that, when changed, run the command again.",
			Optional:            true,
			ElementType:         types.StringType,
			PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
		},
		"exit_code": schema.Int64Attribute{
			MarkdownDescription: "Process exit code. 124 means the command timed out.",
			Computed:            true,
		},
		"stdout": schema.StringAttribute{
			MarkdownDescription: "Standard output of the command.",
			Computed:            true,
			Sensitive:           true,
		},
		"stderr": schema.StringAttribute{
			MarkdownDescription: "Standard error of the command.",
			Computed:            true,
			Sensitive:           true,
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
	command := plan.Command.ValueString()
	if strings.ContainsRune(command, 0) {
		resp.Diagnostics.AddAttributeError(path.Root("command"), "Invalid command", "The command contains a null byte, which Coolify rejects.")
		return
	}
	input := client.ApplicationExecInput{Command: command, Timeout: flex.Int64PtrFromFramework(plan.Timeout), PullRequestID: flex.Int64PtrFromFramework(plan.PullRequestID)}
	flex.SetStrPtr(&input.Container, plan.Container)
	flex.SetStrPtr(&input.ServerUUID, plan.ServerUUID)
	tflog.Debug(ctx, "executing application command", map[string]any{"application_uuid": plan.ApplicationUUID.ValueString()})
	result, err := r.client.ExecApplication(ctx, plan.ApplicationUUID.ValueString(), input)
	if err != nil {
		resp.Diagnostics.AddError("Error executing application command", fmt.Sprintf("application %s: %s", plan.ApplicationUUID.ValueString(), err))
		return
	}
	plan.ExitCode = types.Int64Value(int64(result.ExitCode))
	plan.Stdout = types.StringValue(result.Stdout)
	plan.Stderr = types.StringValue(result.Stderr)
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

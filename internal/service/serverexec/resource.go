package serverexec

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

const typeName = "coolify_server_exec"

var (
	_ resource.Resource                = (*res)(nil)
	_ resource.ResourceWithConfigure   = (*res)(nil)
	_ resource.ResourceWithImportState = (*res)(nil)
)

type res struct{ client *client.Client }

type model struct {
	ServerUUID types.String `tfsdk:"server_uuid"`
	Command    types.String `tfsdk:"command"`
	Timeout    types.Int64  `tfsdk:"timeout"`
	Triggers   types.Map    `tfsdk:"triggers"`
	ExitCode   types.Int64  `tfsdk:"exit_code"`
	Stdout     types.String `tfsdk:"stdout"`
	Stderr     types.String `tfsdk:"stderr"`
}

func NewResource() resource.Resource { return &res{} }

func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_exec"
}

func (r *res) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Runs one command on a Coolify server. Requires Coolify >= v4.8.0 and a token with the terminal ability. The server route accepts only `command` and `timeout`. Destroy does not undo the command. Import is not supported.",
		Attributes: map[string]schema.Attribute{
			"server_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the server.",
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
			"triggers": schema.MapAttribute{
				MarkdownDescription: "Values that, when changed, run the command again.",
				Optional:            true,
				ElementType:         types.StringType,
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"exit_code": schema.Int64Attribute{MarkdownDescription: "Process exit code. 124 means the command timed out.", Computed: true},
			"stdout":    schema.StringAttribute{MarkdownDescription: "Standard output of the command.", Computed: true, Sensitive: true},
			"stderr":    schema.StringAttribute{MarkdownDescription: "Standard error of the command.", Computed: true, Sensitive: true},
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
	tflog.Debug(ctx, "executing server command", map[string]any{"server_uuid": plan.ServerUUID.ValueString()})
	result, err := r.client.ExecServer(ctx, plan.ServerUUID.ValueString(), client.ServerExecInput{
		Command: command,
		Timeout: flex.Int64PtrFromFramework(plan.Timeout),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error executing server command", fmt.Sprintf("server %s: %s", plan.ServerUUID.ValueString(), err))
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

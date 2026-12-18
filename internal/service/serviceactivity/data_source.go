package serviceactivity

import (
	"context"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = (*ds)(nil)
	_ datasource.DataSourceWithConfigure = (*ds)(nil)
)

type ds struct{ client *client.Client }

type model struct {
	ServiceUUID types.String `tfsdk:"service_uuid"`
	ActivityID  types.Int64  `tfsdk:"activity_id"`
	ID          types.Int64  `tfsdk:"id"`
	Status      types.String `tfsdk:"status"`
	ExitCode    types.Int64  `tfsdk:"exit_code"`
	Output      types.String `tfsdk:"output"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
	FinishedAt  types.String `tfsdk:"finished_at"`
}

func NewDataSource() datasource.DataSource { return &ds{} }

func (d *ds) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_activity"
}

func (d *ds) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads one service activity (`GET /services/{uuid}/activities/{activity_id}`). Requires Coolify >= v4.8.0. `output` is sensitive and is null unless the token can read sensitive values.",
		Attributes: map[string]schema.Attribute{
			"service_uuid": schema.StringAttribute{Required: true, MarkdownDescription: "Service UUID.", Validators: []validator.String{validate.UUID()}},
			"activity_id":  schema.Int64Attribute{Required: true, MarkdownDescription: "Activity id."},
			"id":           schema.Int64Attribute{Computed: true, MarkdownDescription: "Activity id returned by Coolify."},
			"status":       schema.StringAttribute{Computed: true, MarkdownDescription: "Activity status."},
			"exit_code":    schema.Int64Attribute{Computed: true, MarkdownDescription: "Process exit code, or null."},
			"output":       schema.StringAttribute{Computed: true, Sensitive: true, MarkdownDescription: "Command output, or null."},
			"created_at":   schema.StringAttribute{Computed: true, MarkdownDescription: "When the activity was created."},
			"updated_at":   schema.StringAttribute{Computed: true, MarkdownDescription: "When the activity was last updated."},
			"finished_at":  schema.StringAttribute{Computed: true, MarkdownDescription: "When the activity finished, or null."},
		},
	}
}

func (d *ds) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *ds) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var plan model
	resp.Diagnostics.Append(req.Config.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.ServiceUUID.IsUnknown() || plan.ActivityID.IsUnknown() {
		return
	}
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_service_activity"})
	got, err := d.client.GetServiceActivity(ctx, plan.ServiceUUID.ValueString(), plan.ActivityID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Error reading service activity", err.Error())
		return
	}
	plan.ID = types.Int64Value(got.ID)
	plan.Status = types.StringValue(got.Status)
	plan.ExitCode = intOrNull(got.ExitCode)
	plan.Output = stringOrNull(got.Output)
	plan.CreatedAt = types.StringValue(got.CreatedAt)
	plan.UpdatedAt = types.StringValue(got.UpdatedAt)
	plan.FinishedAt = stringOrNull(got.FinishedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func intOrNull(v *int64) types.Int64 {
	if v == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*v)
}

func stringOrNull(v *string) types.String {
	if v == nil {
		return types.StringNull()
	}
	return types.StringValue(*v)
}

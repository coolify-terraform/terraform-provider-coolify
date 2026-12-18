package applicationmetrics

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

type point struct {
	TimestampMS types.Int64   `tfsdk:"timestamp_ms"`
	Value       types.Float64 `tfsdk:"value"`
}

type model struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	Minutes         types.Int64  `tfsdk:"minutes"`
	From            types.Int64  `tfsdk:"from"`
	To              types.Int64  `tfsdk:"to"`
	CPU             []point      `tfsdk:"cpu"`
	Memory          []point      `tfsdk:"memory"`
}

func NewDataSource() datasource.DataSource { return &ds{} }

func (d *ds) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_metrics"
}

func seriesAttr(desc string) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		MarkdownDescription: desc,
		Computed:            true,
		NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"timestamp_ms": schema.Int64Attribute{MarkdownDescription: "Unix time in milliseconds.", Computed: true},
			"value":        schema.Float64Attribute{MarkdownDescription: "Sample value.", Computed: true},
		}},
	}
}

func (d *ds) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads Sentinel CPU and memory history for one application (`GET /applications/{uuid}/metrics`). Requires Coolify >= v4.8.0. Null series means metrics are disabled. Optional `minutes`, `from`, and `to` are sent only when set.",
		Attributes: map[string]schema.Attribute{
			"application_uuid": schema.StringAttribute{Required: true, MarkdownDescription: "Application UUID.", Validators: []validator.String{validate.UUID()}},
			"minutes":          schema.Int64Attribute{Optional: true, MarkdownDescription: "History length in minutes. Omit to let Coolify choose the window."},
			"from":             schema.Int64Attribute{Optional: true, MarkdownDescription: "Window start, as Unix seconds. Sent only when set."},
			"to":               schema.Int64Attribute{Optional: true, MarkdownDescription: "Window end, as Unix seconds. Sent only when set."},
			"cpu":              seriesAttr("CPU usage in percent. Null when Coolify returns null."),
			"memory":           seriesAttr("Memory usage in MB. Null when Coolify returns null."),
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
	if plan.ApplicationUUID.IsUnknown() {
		return
	}
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_application_metrics"})
	got, err := d.client.GetApplicationMetrics(ctx, plan.ApplicationUUID.ValueString(), metricQuery(plan.Minutes, plan.From, plan.To))
	if err != nil {
		resp.Diagnostics.AddError("Error reading application metrics", err.Error())
		return
	}
	plan.CPU = points(got.CPU)
	plan.Memory = points(got.Memory)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func metricQuery(minutes, from, to types.Int64) client.MetricQuery {
	q := client.MetricQuery{}
	if v, ok := knownInt(minutes); ok {
		q.Minutes = &v
	}
	if v, ok := knownInt(from); ok {
		q.From = &v
	}
	if v, ok := knownInt(to); ok {
		q.To = &v
	}
	return q
}

func knownInt(v types.Int64) (int64, bool) {
	if v.IsNull() || v.IsUnknown() {
		return 0, false
	}
	return v.ValueInt64(), true
}

func points(in []client.MetricPoint) []point {
	if in == nil {
		return nil
	}
	out := make([]point, len(in))
	for i, p := range in {
		out[i] = point{TimestampMS: types.Int64Value(p.TimestampMS), Value: types.Float64Value(p.Value)}
	}
	return out
}

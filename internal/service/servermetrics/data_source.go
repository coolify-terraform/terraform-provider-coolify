package servermetrics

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
	ServerUUID types.String `tfsdk:"server_uuid"`
	Minutes    types.Int64  `tfsdk:"minutes"`
	From       types.Int64  `tfsdk:"from"`
	To         types.Int64  `tfsdk:"to"`
	Types      types.String `tfsdk:"types"`
	CPU        []point      `tfsdk:"cpu"`
	Memory     []point      `tfsdk:"memory"`
	Disk       []point      `tfsdk:"disk"`
	Network    []point      `tfsdk:"network"`
	Load       []point      `tfsdk:"load"`
}

func NewDataSource() datasource.DataSource { return &ds{} }

func (d *ds) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_metrics"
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
		MarkdownDescription: "Reads Sentinel host metrics for one server (`GET /servers/{uuid}/metrics`). Requires Coolify >= v4.8.0. Optional `minutes`, `from`, `to`, and `types` are sent only when set. `types` is a comma-separated list of cpu, memory, disk, network, and load. Coolify's default is cpu,memory.",
		Attributes: map[string]schema.Attribute{
			"server_uuid": schema.StringAttribute{Required: true, MarkdownDescription: "Server UUID.", Validators: []validator.String{validate.UUID()}},
			"minutes":     schema.Int64Attribute{Optional: true, MarkdownDescription: "History length in minutes."},
			"from":        schema.Int64Attribute{Optional: true, MarkdownDescription: "Window start, as Unix seconds."},
			"to":          schema.Int64Attribute{Optional: true, MarkdownDescription: "Window end, as Unix seconds."},
			"types":       schema.StringAttribute{Optional: true, MarkdownDescription: "Comma-separated metric names: cpu, memory, disk, network, load."},
			"cpu":         seriesAttr("CPU samples. Null when the response omits cpu."),
			"memory":      seriesAttr("Memory samples. Null when the response omits memory."),
			"disk":        seriesAttr("Disk samples. Null when the response omits disk."),
			"network":     seriesAttr("Network samples. Null when the response omits network."),
			"load":        seriesAttr("Load samples. Null when the response omits load."),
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
	if plan.ServerUUID.IsUnknown() {
		return
	}
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_server_metrics"})
	q := metricQuery(plan.Minutes, plan.From, plan.To)
	if !plan.Types.IsNull() && !plan.Types.IsUnknown() {
		q.Types = plan.Types.ValueString()
	}
	got, err := d.client.GetServerMetrics(ctx, plan.ServerUUID.ValueString(), q)
	if err != nil {
		resp.Diagnostics.AddError("Error reading server metrics", err.Error())
		return
	}
	plan.CPU = points(got.CPU)
	plan.Memory = points(got.Memory)
	plan.Disk = points(got.Disk)
	plan.Network = points(got.Network)
	plan.Load = points(got.Load)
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

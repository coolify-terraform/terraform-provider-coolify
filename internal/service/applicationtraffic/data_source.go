package applicationtraffic

import (
	"context"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	ApplicationUUID    types.String `tfsdk:"application_uuid"`
	Range              types.String `tfsdk:"range"`
	Enabled            types.Bool   `tfsdk:"enabled"`
	LatencyApproximate types.Bool   `tfsdk:"latency_approximate"`
	UniquesApproximate types.Bool   `tfsdk:"uniques_approximate"`
	Overview           types.String `tfsdk:"overview"`
	Series             types.String `tfsdk:"series"`
	TopPaths           types.String `tfsdk:"top_paths"`
	Breakdowns         types.String `tfsdk:"breakdowns"`
	Attribution        types.String `tfsdk:"attribution"`
}

func NewDataSource() datasource.DataSource { return &ds{} }

func (d *ds) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_traffic"
}

func (d *ds) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads Sentinel traffic for one application (`GET /applications/{uuid}/traffic`). Requires Coolify >= v4.8.0. `range` is sent only when set (24h, 7d, or 30d). Nested reports are JSON. Null JSON stays null.",
		Attributes: map[string]schema.Attribute{
			"application_uuid":    schema.StringAttribute{Required: true, MarkdownDescription: "Application UUID.", Validators: []validator.String{validate.UUID()}},
			"range":               schema.StringAttribute{Optional: true, MarkdownDescription: "Window: 24h, 7d, or 30d.", Validators: []validator.String{stringvalidator.OneOf("24h", "7d", "30d")}},
			"enabled":             schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether traffic analytics is enabled for the server."},
			"latency_approximate": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether latency figures are approximate."},
			"uniques_approximate": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether unique visitor figures are approximate."},
			"overview":            schema.StringAttribute{Computed: true, MarkdownDescription: "Overview JSON, or null."},
			"series":              schema.StringAttribute{Computed: true, MarkdownDescription: "Time series JSON, or null."},
			"top_paths":           schema.StringAttribute{Computed: true, MarkdownDescription: "Top paths JSON, or null."},
			"breakdowns":          schema.StringAttribute{Computed: true, MarkdownDescription: "Breakdowns JSON, or null."},
			"attribution":         schema.StringAttribute{Computed: true, MarkdownDescription: "Attribution JSON, or null."},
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
	window := ""
	if !plan.Range.IsNull() && !plan.Range.IsUnknown() {
		window = plan.Range.ValueString()
	}
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_application_traffic"})
	got, err := d.client.GetApplicationTraffic(ctx, plan.ApplicationUUID.ValueString(), window)
	if err != nil {
		resp.Diagnostics.AddError("Error reading application traffic", err.Error())
		return
	}
	applyTraffic(&plan.Enabled, &plan.LatencyApproximate, &plan.UniquesApproximate, &plan.Overview, &plan.Series, &plan.TopPaths, &plan.Breakdowns, &plan.Attribution, got)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func applyTraffic(enabled, latency, uniques *types.Bool, overview, series, paths, breakdowns, attribution *types.String, got *client.TrafficReport) {
	*enabled = types.BoolValue(got.Enabled)
	*latency = boolOrNull(got.LatencyApproximate)
	*uniques = boolOrNull(got.UniquesApproximate)
	*overview = jsonOrNull(got.OverviewPresent, got.OverviewJSON)
	*series = jsonOrNull(got.SeriesPresent, got.SeriesJSON)
	*paths = jsonOrNull(got.TopPathsPresent, got.TopPathsJSON)
	*breakdowns = jsonOrNull(got.BreakdownsPresent, got.BreakdownsJSON)
	*attribution = jsonOrNull(got.AttributionPresent, got.AttributionJSON)
}

func boolOrNull(v *bool) types.Bool {
	if v == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*v)
}

func jsonOrNull(present bool, raw string) types.String {
	if !present {
		return types.StringNull()
	}
	return types.StringValue(raw)
}

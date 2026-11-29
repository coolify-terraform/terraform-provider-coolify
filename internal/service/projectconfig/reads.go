package projectconfig

import (
	"context"
	"encoding/json"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type exportDS struct {
	client  *client.Client
	kind    string
	feature string
}

type envExportModel struct {
	EnvironmentUUID types.String `tfsdk:"environment_uuid"`
	Document        types.String `tfsdk:"document"`
}

type appExportModel struct {
	ApplicationUUID types.String `tfsdk:"application_uuid"`
	Document        types.String `tfsdk:"document"`
}

func NewEnvironmentExportDataSource() datasource.DataSource {
	return &exportDS{kind: "environment", feature: "environment config export"}
}

func NewApplicationExportDataSource() datasource.DataSource {
	return &exportDS{kind: "application", feature: "application config export"}
}

func (d *exportDS) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	if d.kind == "application" {
		resp.TypeName = req.ProviderTypeName + "_application_config_export"
		return
	}
	resp.TypeName = req.ProviderTypeName + "_environment_config_export"
}

func (d *exportDS) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	idName := "environment_uuid"
	idDesc := "UUID of the environment."
	summary := "Exports an environment as coolify.json. Requires Coolify >= v4.8.0 and a token that can read sensitive data."
	if d.kind == "application" {
		idName = "application_uuid"
		idDesc = "UUID of the application."
		summary = "Exports one application as coolify.json for its environment. Requires Coolify >= v4.8.0 and a token that can read sensitive data. Variable values are not included."
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: summary,
		Attributes: map[string]schema.Attribute{
			idName:     schema.StringAttribute{MarkdownDescription: idDesc, Required: true, Validators: []validator.String{validate.UUID()}},
			"document": schema.StringAttribute{MarkdownDescription: "The coolify.json document.", Computed: true},
		},
	}
}

func (d *exportDS) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *exportDS) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.kind == "application" {
		var model appExportModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
		if resp.Diagnostics.HasError() {
			return
		}
		tflog.Debug(ctx, "reading application config export", map[string]any{"application_uuid": model.ApplicationUUID.ValueString()})
		doc, err := d.client.ExportApplicationConfig(ctx, model.ApplicationUUID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error exporting coolify.json", err.Error())
			return
		}
		model.Document = types.StringValue(compactRaw(doc))
		resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
		return
	}
	var model envExportModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "reading environment config export", map[string]any{"environment_uuid": model.EnvironmentUUID.ValueString()})
	doc, err := d.client.ExportEnvironmentConfig(ctx, model.EnvironmentUUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error exporting coolify.json", err.Error())
		return
	}
	model.Document = types.StringValue(compactRaw(doc))
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

type revisionsDS struct{ client *client.Client }

type revisionsModel struct {
	LinkUUID  types.String `tfsdk:"link_uuid"`
	Revisions types.String `tfsdk:"revisions"`
}

func NewRevisionsDataSource() datasource.DataSource { return &revisionsDS{} }

func (d *revisionsDS) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_config_revisions"
}

func (d *revisionsDS) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists coolify.json revisions for a link, newest first. Requires Coolify >= v4.8.0. `revisions` is a JSON array.",
		Attributes: map[string]schema.Attribute{
			"link_uuid": schema.StringAttribute{MarkdownDescription: "UUID of the coolify.json link.", Required: true, Validators: []validator.String{validate.UUID()}},
			"revisions": schema.StringAttribute{MarkdownDescription: "JSON array of revisions. Each object has uuid, trigger, commit_sha, file_hash, status, error, plan, approved_at, applied_at, and created_at.", Computed: true},
		},
	}
}

func (d *revisionsDS) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *revisionsDS) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var model revisionsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rows, err := d.client.ListProjectConfigRevisions(ctx, model.LinkUUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading project config revisions", err.Error())
		return
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		resp.Diagnostics.AddError("Error reading project config revisions", err.Error())
		return
	}
	model.Revisions = types.StringValue(compactRaw(encoded))
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

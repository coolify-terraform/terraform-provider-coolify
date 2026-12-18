package project

import (
	"context"
	"fmt"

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
	_ datasource.DataSource              = (*projectDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*projectDataSource)(nil)
)

// projectDataSource is the data source implementation for a single Coolify project.
type projectDataSource struct {
	client *client.Client
}

// projectDataSourceModel maps the data source schema data.
type projectDataSourceModel struct {
	UUID            types.String `tfsdk:"uuid"`
	Name            types.String `tfsdk:"name"`
	Description     types.String `tfsdk:"description"`
	IconPath        types.String `tfsdk:"icon_path"`
	IconStorageType types.String `tfsdk:"icon_storage_type"`
}

// NewDataSource returns a new project data source instance.
func NewDataSource() datasource.DataSource {
	return &projectDataSource{}
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Use this data source to retrieve information about a single Coolify project by its UUID.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the project to look up.",
				Required:            true,
				Validators:          []validator.String{validate.UUID()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the project.",
				Computed:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "A description of the project.",
				Computed:            true,
			},
			"icon_path": schema.StringAttribute{
				MarkdownDescription: "Storage path of the project icon uploaded in the Coolify UI. " +
					"Read-only. Present on GET /projects/{uuid} on Coolify >= v4.3.3; " +
					"omitted from the list endpoint and older instances.",
				Computed: true,
			},
			"icon_storage_type": schema.StringAttribute{
				MarkdownDescription: "Icon storage backend (`local` or `s3`). Read-only. " +
					"Present on GET /projects/{uuid} on Coolify >= v4.3.3.",
				Computed: true,
			},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config projectDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.UUID.IsUnknown() {
		return
	}

	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_project"})

	uuid := config.UUID.ValueString()
	project, err := d.client.GetProject(ctx, uuid)
	if err != nil {
		resp.Diagnostics.AddError("Error reading project", fmt.Sprintf("Could not read project %s: %s", uuid, err))
		return
	}

	config.UUID = types.StringValue(project.UUID)
	config.Name = types.StringValue(project.Name)
	config.Description = flex.StringToFramework(project.Description)
	config.IconPath = flex.StringToFramework(project.IconPath)
	config.IconStorageType = flex.StringToFramework(project.IconStorageType)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

package notificationntfy

import (
	"context"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = (*ntfyDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*ntfyDataSource)(nil)
)

type ntfyDataSource struct {
	client *client.Client
}

// NewDataSource returns the team Ntfy notification data source.
func NewDataSource() datasource.DataSource {
	return &ntfyDataSource{}
}

func (d *ntfyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_notification_ntfy"
}

func (d *ntfyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	sens := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: desc + " Coolify may omit this unless the API token can read sensitive fields (`read:sensitive` or root).",
			Computed:            true,
			Sensitive:           true,
		}
	}
	attrs := map[string]schema.Attribute{
		"id":               notificationcommon.IDAttributeDS(),
		"enabled":          notificationcommon.EnabledAttributeDS("Ntfy"),
		"url":              sens("Ntfy server URL."),
		"topic":            sens("Ntfy topic."),
		"auth_method":      schema.StringAttribute{MarkdownDescription: "Ntfy auth method: `none`, `token`, or `basic`.", Computed: true},
		"token":            sens("Ntfy token."),
		"username":         sens("Ntfy username."),
		"password":         sens("Ntfy password."),
		"priority_success": schema.Int64Attribute{MarkdownDescription: "Priority for success notifications (1-5).", Computed: true},
		"priority_info":    schema.Int64Attribute{MarkdownDescription: "Priority for info notifications (1-5).", Computed: true},
		"priority_warning": schema.Int64Attribute{MarkdownDescription: "Priority for warning notifications (1-5).", Computed: true},
		"priority_error":   schema.Int64Attribute{MarkdownDescription: "Priority for error notifications (1-5).", Computed: true},
		"server_auto_update": schema.BoolAttribute{
			MarkdownDescription: "Whether server auto-update notifications are enabled.",
			Computed:            true,
		},
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the current team's Ntfy notification settings. " +
			"This is a team-scoped singleton (selected by the API token). Requires Coolify >= v4.8.0.",
		Attributes: notificationcommon.MergeDSAttrs(attrs, notificationcommon.EventDataSourceAttrs("Ntfy")),
	}
}

func (d *ntfyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *ntfyDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_notification_ntfy"})
	got, err := d.client.GetNtfyNotifications(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Ntfy notifications", err.Error())
		return
	}
	var state model
	if err := flatten(d.client, got, &state); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

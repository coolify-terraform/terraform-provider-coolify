package notificationgotify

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
	_ datasource.DataSource              = (*gotifyDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*gotifyDataSource)(nil)
)

type gotifyDataSource struct {
	client *client.Client
}

// NewDataSource returns the team Gotify notification data source.
func NewDataSource() datasource.DataSource {
	return &gotifyDataSource{}
}

func (d *gotifyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_notification_gotify"
}

func (d *gotifyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	sens := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: desc + " Coolify omits this unless the API token can read sensitive fields (`read:sensitive` or root).",
			Computed:            true,
			Sensitive:           true,
		}
	}
	attrs := map[string]schema.Attribute{
		"id":      notificationcommon.IDAttributeDS(),
		"enabled": notificationcommon.EnabledAttributeDS("Gotify"),
		"url":     sens("Gotify server URL."),
		"token":   sens("Gotify application token."),
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the current team's Gotify notification settings. " +
			"This is a team-scoped singleton (selected by the API token). " +
			"The routes exist on Coolify next. Stable 4.7.11 returns 404. " +
			"A preview image can report `4.8.0-rc.1` before those routes are in the image, and that image also returns 404. " +
			"The provider rejects the read when the reported version is below `4.8.0`.",
		Attributes: notificationcommon.MergeDSAttrs(attrs, notificationcommon.EventDataSourceAttrs("Gotify")),
	}
}

func (d *gotifyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *gotifyDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_notification_gotify"})
	got, err := d.client.GetGotifyNotifications(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Gotify notifications", err.Error())
		return
	}
	var state gotifyModel
	if err := flatten(d.client, got, &state); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

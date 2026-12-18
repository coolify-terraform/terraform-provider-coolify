package server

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
	_ datasource.DataSource              = &serverDataSource{}
	_ datasource.DataSourceWithConfigure = &serverDataSource{}
)

type serverDataSource struct {
	client *client.Client
}

type serverDataSourceModel struct {
	UUID                                     types.String `tfsdk:"uuid"`
	Name                                     types.String `tfsdk:"name"`
	Description                              types.String `tfsdk:"description"`
	IP                                       types.String `tfsdk:"ip"`
	Port                                     types.Int64  `tfsdk:"port"`
	User                                     types.String `tfsdk:"user"`
	IsBuildServer                            types.Bool   `tfsdk:"is_build_server"`
	ServerRole                               types.String `tfsdk:"server_role"`
	IsReachable                              types.Bool   `tfsdk:"is_reachable"`
	IsUsable                                 types.Bool   `tfsdk:"is_usable"`
	ConcurrentBuilds                         types.Int64  `tfsdk:"concurrent_builds"`
	DynamicTimeout                           types.Int64  `tfsdk:"dynamic_timeout"`
	DeploymentQueueLimit                     types.Int64  `tfsdk:"deployment_queue_limit"`
	ConnectionTimeout                        types.Int64  `tfsdk:"connection_timeout"`
	ServerDiskUsageNotificationThreshold     types.Int64  `tfsdk:"server_disk_usage_notification_threshold"`
	ServerDiskUsageNotificationIntervalHours types.Int64  `tfsdk:"server_disk_usage_notification_interval_hours"`
	ServerDiskUsageCheckFrequency            types.String `tfsdk:"server_disk_usage_check_frequency"`
	ComposeVersion                           types.String `tfsdk:"compose_version"`
	ComposeVersionCheckedAt                  types.String `tfsdk:"compose_version_checked_at"`
	DockerVersion                            types.String `tfsdk:"docker_version"`
	DockerVersionCheckedAt                   types.String `tfsdk:"docker_version_checked_at"`
	BackupCompressionCPUPercentage           types.Int64  `tfsdk:"backup_compression_cpu_percentage"`
}

func serverDataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"uuid": schema.StringAttribute{
			MarkdownDescription: "The unique identifier of the server.",
			Computed:            true,
		},
		"name": schema.StringAttribute{
			MarkdownDescription: "The name of the server.",
			Computed:            true,
		},
		"description": schema.StringAttribute{
			MarkdownDescription: "A description of the server.",
			Computed:            true,
		},
		"ip": schema.StringAttribute{
			MarkdownDescription: "The IP address of the server.",
			Computed:            true,
		},
		"port": schema.Int64Attribute{
			MarkdownDescription: "The SSH port of the server.",
			Computed:            true,
		},
		"user": schema.StringAttribute{
			MarkdownDescription: "The SSH user for connecting to the server.",
			Computed:            true,
		},
		"is_build_server": schema.BoolAttribute{
			MarkdownDescription: "Whether this server is used for building applications.",
			Computed:            true,
		},
		"server_role": schema.StringAttribute{
			MarkdownDescription: "Server role (`deployment`, `build`, or `both`). Coolify >= 4.4.",
			Computed:            true,
		},
		"is_reachable": schema.BoolAttribute{
			MarkdownDescription: "Whether the server is currently reachable.",
			Computed:            true,
		},
		"is_usable": schema.BoolAttribute{
			MarkdownDescription: "Whether the server is currently usable for deployments.",
			Computed:            true,
		},
		"concurrent_builds": schema.Int64Attribute{
			MarkdownDescription: "How many deployments can run in parallel on this server.",
			Computed:            true,
		},
		"dynamic_timeout": schema.Int64Attribute{
			MarkdownDescription: "Timeout in seconds for Docker operations (pull, build, health check) during deployment.",
			Computed:            true,
		},
		"deployment_queue_limit": schema.Int64Attribute{
			MarkdownDescription: "Maximum number of queued deployments.",
			Computed:            true,
		},
		"connection_timeout": schema.Int64Attribute{
			MarkdownDescription: "SSH connection timeout in seconds.",
			Computed:            true,
		},
		"server_disk_usage_notification_threshold": schema.Int64Attribute{
			MarkdownDescription: "Disk usage percentage at which a notification is sent.",
			Computed:            true,
		},
		"server_disk_usage_check_frequency": schema.StringAttribute{
			MarkdownDescription: "Cron expression for how often disk usage is checked.",
			Computed:            true,
		},
		"server_disk_usage_notification_interval_hours": schema.Int64Attribute{
			MarkdownDescription: "Minimum hours between high disk usage notifications. Present on Coolify 4.4 tip. Empty on older instances.",
			Computed:            true,
		},
		"compose_version": schema.StringAttribute{
			MarkdownDescription: "Docker Compose version reported by Coolify for this server (host probe). " +
				"Populated on Coolify >= v4.3.2 when the host has been probed. Empty on older instances.",
			Computed: true,
		},
		"compose_version_checked_at": schema.StringAttribute{
			MarkdownDescription: "When Coolify last checked the Compose version on this server.",
			Computed:            true,
		},
		"docker_version": schema.StringAttribute{
			MarkdownDescription: "Docker engine version reported by Coolify for this server (host probe). " +
				"Populated on Coolify >= v4.3.2 when the host has been probed. Empty on older instances.",
			Computed: true,
		},
		"docker_version_checked_at": schema.StringAttribute{
			MarkdownDescription: "When Coolify last checked the Docker version on this server.",
			Computed:            true,
		},
		"backup_compression_cpu_percentage": schema.Int64Attribute{
			MarkdownDescription: "CPU percentage Coolify uses when compressing volume backups. " +
				"Read-only. Present on Coolify >= v4.3.3; empty on older instances.",
			Computed: true,
		},
	}
}

func flattenServerDataSourceModel(srv client.Server) serverDataSourceModel {
	model := serverDataSourceModel{
		UUID:          types.StringValue(srv.UUID),
		Name:          types.StringValue(srv.Name),
		Description:   flex.StringToFramework(srv.Description),
		IP:            types.StringValue(srv.IP),
		Port:          types.Int64Value(int64(srv.Port)),
		User:          types.StringValue(srv.User),
		IsBuildServer: types.BoolValue(srv.IsBuildServer),
		IsReachable:   types.BoolValue(srv.IsReachable),
		IsUsable:      types.BoolValue(srv.IsUsable),
	}
	role := srv.ServerRole
	if role == "" && srv.Settings != nil {
		role = srv.Settings.ServerRole
	}
	if role != "" {
		model.ServerRole = types.StringValue(role)
	}
	if role == "build" && !srv.IsBuildServer {
		model.IsBuildServer = types.BoolValue(true)
	}

	if srv.Settings == nil {
		return model
	}

	connectionTimeout := srv.Settings.ConnectionTimeout
	if connectionTimeout == 0 {
		connectionTimeout = 10
	}
	model.ConcurrentBuilds = types.Int64Value(int64(srv.Settings.ConcurrentBuilds))
	model.DynamicTimeout = types.Int64Value(int64(srv.Settings.DynamicTimeout))
	model.DeploymentQueueLimit = types.Int64Value(int64(srv.Settings.DeploymentQueueLimit))
	model.ConnectionTimeout = types.Int64Value(int64(connectionTimeout))
	model.ServerDiskUsageNotificationThreshold = types.Int64Value(int64(srv.Settings.ServerDiskUsageNotificationThreshold))
	model.ServerDiskUsageCheckFrequency = flex.StringToFramework(srv.Settings.ServerDiskUsageCheckFrequency)
	if srv.Settings.ServerDiskUsageNotificationIntervalHours != nil {
		model.ServerDiskUsageNotificationIntervalHours = types.Int64Value(int64(*srv.Settings.ServerDiskUsageNotificationIntervalHours))
	} else {
		model.ServerDiskUsageNotificationIntervalHours = types.Int64Null()
	}
	model.ComposeVersion = flex.StringToFramework(srv.Settings.ComposeVersion)
	model.ComposeVersionCheckedAt = flex.StringToFramework(srv.Settings.ComposeVersionCheckedAt)
	model.DockerVersion = flex.StringToFramework(srv.Settings.DockerVersion)
	model.DockerVersionCheckedAt = flex.StringToFramework(srv.Settings.DockerVersionCheckedAt)
	if srv.Settings.BackupCompressionCPUPercentage != nil {
		model.BackupCompressionCPUPercentage = types.Int64Value(int64(*srv.Settings.BackupCompressionCPUPercentage))
	} else {
		model.BackupCompressionCPUPercentage = types.Int64Null()
	}

	return model
}

// NewDataSource returns a new server data source.
func NewDataSource() datasource.DataSource {
	return &serverDataSource{}
}

func (d *serverDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server"
}

func (d *serverDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := serverDataSourceAttributes()
	attributes["uuid"] = schema.StringAttribute{
		MarkdownDescription: "The unique identifier of the server.",
		Required:            true,
		Validators:          []validator.String{validate.UUID()},
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieves information about a Coolify server.",
		Attributes:          attributes,
	}
}

func (d *serverDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *serverDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config serverDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.UUID.IsUnknown() {
		return
	}

	tflog.Debug(ctx, "reading data source", map[string]interface{}{"data_source_type": "coolify_server"})

	srv, err := d.client.GetServer(ctx, config.UUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading server", fmt.Sprintf("server %s: %s", config.UUID.ValueString(), err))
		return
	}

	config = flattenServerDataSourceModel(*srv)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

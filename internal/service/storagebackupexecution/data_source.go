package storagebackupexecution

import (
	"context"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource                   = (*listDataSource)(nil)
	_ datasource.DataSourceWithConfigure      = (*listDataSource)(nil)
	_ datasource.DataSourceWithValidateConfig = (*listDataSource)(nil)
)

type listDataSource struct {
	client *client.Client
}

type listModel struct {
	ApplicationUUID types.String     `tfsdk:"application_uuid"`
	ServiceUUID     types.String     `tfsdk:"service_uuid"`
	DatabaseUUID    types.String     `tfsdk:"database_uuid"`
	StorageUUID     types.String     `tfsdk:"storage_uuid"`
	Page            types.Int64      `tfsdk:"page"`
	PerPage         types.Int64      `tfsdk:"per_page"`
	UUID            types.String     `tfsdk:"uuid"`
	MessageIncluded types.Bool       `tfsdk:"message_included"`
	Executions      []executionModel `tfsdk:"executions"`
	Pagination      *paginationModel `tfsdk:"pagination"`
}

type executionModel struct {
	UUID                types.String `tfsdk:"uuid"`
	Status              types.String `tfsdk:"status"`
	Size                types.Int64  `tfsdk:"size"`
	Filename            types.String `tfsdk:"filename"`
	S3Uploaded          types.Bool   `tfsdk:"s3_uploaded"`
	LocalStorageDeleted types.Bool   `tfsdk:"local_storage_deleted"`
	S3StorageDeleted    types.Bool   `tfsdk:"s3_storage_deleted"`
	CreatedAt           types.String `tfsdk:"created_at"`
	FinishedAt          types.String `tfsdk:"finished_at"`
	Message             types.String `tfsdk:"message"`
}

type paginationModel struct {
	Page    types.Int64 `tfsdk:"page"`
	PerPage types.Int64 `tfsdk:"per_page"`
	Total   types.Int64 `tfsdk:"total"`
}

const listDescription = "Reads one page of storage backup runs for an application, database, or service volume. " +
	"This is not `coolify_backup_executions` (database dump history) and it does not create runs.\n\n" +
	"Omitted `page` and `per_page` stay out of the query. Coolify then uses page 1 and 50 per page. " +
	"`pagination` is the page Coolify returned. `pagination.total` can be larger than the length of `executions`. " +
	"The provider does not request later pages.\n\n" +
	"The provider calls `GET .../storages/{storage_uuid}/backups/executions` on every reported version, including 4.8.x. " +
	"A Coolify build that answers with an unmatched 404 does not serve the list. The read fails. It does not become an empty list. " +
	"Git tag `v4.7.11` (CDN stable, image `latest`) does not register the route. Current main reports `4.7.11` and does have the route. " +
	"Tag `v4.8.0-rc.1` removed the route and tag `v4.8.0-rc.2` restored the same JSON, so a version string is not used to skip the call.\n\n" +
	"`message` is present only when the token has `read:sensitive` or root. `message_included` is that decision."

// NewDataSource returns the storage backup execution list.
func NewDataSource() datasource.DataSource {
	return &listDataSource{}
}

func (d *listDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage_backup_executions"
}

func (d *listDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	parent := func(desc string, extra ...validator.String) schema.StringAttribute {
		vals := []validator.String{validate.UUID()}
		vals = append(vals, extra...)
		return schema.StringAttribute{
			MarkdownDescription: desc + " The read fails when the build answers with an unmatched 404. Git tag v4.7.11 does not register the route.",
			Optional:            true,
			Validators:          vals,
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: listDescription,
		Attributes: map[string]schema.Attribute{
			"application_uuid": parent(
				"UUID of the application that owns the storage. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid`.",
				stringvalidator.ExactlyOneOf(path.MatchRoot("service_uuid"), path.MatchRoot("database_uuid")),
			),
			"service_uuid":  parent("UUID of the service that owns the storage. Exactly one parent UUID."),
			"database_uuid": parent("UUID of the database that owns the storage. Exactly one parent UUID."),
			"storage_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the persistent volume or directory storage.",
				Required:            true,
				Validators:          []validator.String{validate.UUID()},
			},
			"page": schema.Int64Attribute{
				MarkdownDescription: "Page to request, starting at 1. Omit this to leave Coolify's default of 1 out of the query.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"per_page": schema.Int64Attribute{
				MarkdownDescription: "Page size, from 1 to 100. Omit this to leave Coolify's default of 50 out of the query.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 100)},
			},
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the backup schedule.",
				Computed:            true,
			},
			"message_included": schema.BoolAttribute{
				MarkdownDescription: "True when Coolify included each run's message because the token can read sensitive fields.",
				Computed:            true,
			},
			"executions": schema.ListNestedAttribute{
				MarkdownDescription: "Runs on this page, newest first. A page past the end is an empty list.",
				Computed:            true,
				NestedObject:        schema.NestedAttributeObject{Attributes: executionAttrs()},
			},
			"pagination": schema.SingleNestedAttribute{
				MarkdownDescription: "Page Coolify returned. `total` counts every run, before this page is sliced.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"page":     schema.Int64Attribute{Computed: true, MarkdownDescription: "Page number Coolify returned."},
					"per_page": schema.Int64Attribute{Computed: true, MarkdownDescription: "Page size Coolify used."},
					"total":    schema.Int64Attribute{Computed: true, MarkdownDescription: "Runs on the schedule."},
				},
			},
		},
	}
}

func executionAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"uuid":   schema.StringAttribute{Computed: true, MarkdownDescription: "UUID of the run."},
		"status": schema.StringAttribute{Computed: true, MarkdownDescription: "Run status: `running`, `success`, or `failed`."},
		"size": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Bytes stored. Null when Coolify has not recorded a size.",
		},
		"filename": schema.StringAttribute{Computed: true, MarkdownDescription: "Archive file name. Null when absent."},
		"s3_uploaded": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "True when the archive was uploaded to S3. Null when Coolify has not recorded it.",
		},
		"local_storage_deleted": schema.BoolAttribute{Computed: true, MarkdownDescription: "True when the local archive was deleted."},
		"s3_storage_deleted":    schema.BoolAttribute{Computed: true, MarkdownDescription: "True when the S3 archive was deleted."},
		"created_at":            schema.StringAttribute{Computed: true, MarkdownDescription: "When the run started."},
		"finished_at":           schema.StringAttribute{Computed: true, MarkdownDescription: "When the run finished. Null while it is running."},
		"message": schema.StringAttribute{
			Computed:            true,
			Sensitive:           true,
			MarkdownDescription: "Run output. Null unless the token has `read:sensitive` or root.",
		},
	}
}

func (d *listDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = flex.ConfigureDataSourceClient(req, &resp.Diagnostics)
}

func (d *listDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data listModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !parentsKnown(data) {
		return
	}
	if parentCount(data) != 1 {
		resp.Diagnostics.AddError(
			"Exactly one parent",
			"Exactly one of application_uuid, service_uuid, or database_uuid must be set.",
		)
	}
}

func (d *listDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data listModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !parentsKnown(data) {
		return
	}
	if parentCount(data) != 1 {
		resp.Diagnostics.AddError(
			"Exactly one parent",
			"Exactly one of application_uuid, service_uuid, or database_uuid must be set.",
		)
		return
	}
	if data.StorageUUID.IsUnknown() || data.Page.IsUnknown() || data.PerPage.IsUnknown() {
		return
	}
	parentType, parentUUID := parentOf(data)
	tflog.Debug(ctx, "reading data source", map[string]interface{}{
		"data_source_type": "coolify_storage_backup_executions",
		"parent_type":      parentType,
		"page":             int64OrZero(data.Page),
	})
	got, err := d.client.ListVolumeBackupExecutions(ctx, parentType, parentUUID, data.StorageUUID.ValueString(), int64Ptr(data.Page), int64Ptr(data.PerPage))
	if err != nil {
		resp.Diagnostics.AddError("Error reading storage backup executions", err.Error())
		return
	}
	flattenList(&data, got)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func parentsKnown(data listModel) bool {
	for _, v := range []types.String{data.ApplicationUUID, data.ServiceUUID, data.DatabaseUUID} {
		if v.IsUnknown() {
			return false
		}
	}
	return true
}

func configured(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueString() != ""
}

func parentCount(data listModel) int {
	n := 0
	for _, v := range []types.String{data.ApplicationUUID, data.ServiceUUID, data.DatabaseUUID} {
		if configured(v) {
			n++
		}
	}
	return n
}

func parentOf(data listModel) (string, string) {
	switch {
	case configured(data.ApplicationUUID):
		return "applications", data.ApplicationUUID.ValueString()
	case configured(data.ServiceUUID):
		return "services", data.ServiceUUID.ValueString()
	default:
		return "databases", data.DatabaseUUID.ValueString()
	}
}

func int64Ptr(v types.Int64) *int64 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	n := v.ValueInt64()
	return &n
}

func int64OrZero(v types.Int64) int64 {
	if v.IsNull() || v.IsUnknown() {
		return 0
	}
	return v.ValueInt64()
}

func flattenList(data *listModel, got *client.VolumeBackupExecutionList) {
	data.UUID = types.StringValue(got.UUID)
	data.MessageIncluded = types.BoolValue(got.MessageIncluded)
	data.Pagination = &paginationModel{
		Page:    types.Int64Value(got.Page),
		PerPage: types.Int64Value(got.PerPage),
		Total:   types.Int64Value(got.Total),
	}
	rows := make([]executionModel, 0, len(got.Executions))
	for _, row := range got.Executions {
		rows = append(rows, flattenExecution(row))
	}
	data.Executions = rows
}

func flattenExecution(row client.VolumeBackupExecution) executionModel {
	return executionModel{
		UUID:                types.StringValue(row.UUID),
		Status:              types.StringValue(row.Status),
		Size:                int64FromPtr(row.Size),
		Filename:            stringFromPtr(row.Filename),
		S3Uploaded:          boolFromPtr(row.S3Uploaded),
		LocalStorageDeleted: types.BoolValue(row.LocalStorageDeleted),
		S3StorageDeleted:    types.BoolValue(row.S3StorageDeleted),
		CreatedAt:           types.StringValue(row.CreatedAt),
		FinishedAt:          stringFromPtr(row.FinishedAt),
		Message:             stringFromPtr(row.Message),
	}
}

func int64FromPtr(v *int64) types.Int64 {
	if v == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*v)
}

func stringFromPtr(v *string) types.String {
	if v == nil {
		return types.StringNull()
	}
	return types.StringValue(*v)
}

func boolFromPtr(v *bool) types.Bool {
	if v == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*v)
}

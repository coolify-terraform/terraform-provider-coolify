package database

import (
	"context"
	"fmt"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type CommonModel struct {
	Timeouts    timeouts.Value `tfsdk:"timeouts"`
	UUID        types.String   `tfsdk:"uuid"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	ProjectUUID types.String   `tfsdk:"project_uuid"`
	ServerUUID  types.String   `tfsdk:"server_uuid"`
	// DestinationUUID is create-only. Coolify stores destination_id on the morph;
	// GET does not return destination_uuid. Preserve from state after create.
	DestinationUUID         types.String `tfsdk:"destination_uuid"`
	EnvironmentName         types.String `tfsdk:"environment_name"`
	EnvironmentUUID         types.String `tfsdk:"environment_uuid"`
	Image                   types.String `tfsdk:"image"`
	IsPublic                types.Bool   `tfsdk:"is_public"`
	PublicPort              types.Int64  `tfsdk:"public_port"`
	LimitsMemory            types.String `tfsdk:"limits_memory"`
	LimitsMemorySwap        types.String `tfsdk:"limits_memory_swap"`
	LimitsMemorySwappiness  types.Int64  `tfsdk:"limits_memory_swappiness"`
	LimitsMemoryReservation types.String `tfsdk:"limits_memory_reservation"`
	LimitsCPUs              types.String `tfsdk:"limits_cpus"`
	LimitsCPUSet            types.String `tfsdk:"limits_cpuset"`
	LimitsCPUShares         types.Int64  `tfsdk:"limits_cpu_shares"`
	PortsMappings           types.String `tfsdk:"ports_mappings"`
	CustomDockerRunOptions  types.String `tfsdk:"custom_docker_run_options"`
	PublicPortTimeout       types.Int64  `tfsdk:"public_port_timeout"`
	IsLogDrainEnabled       types.Bool   `tfsdk:"is_log_drain_enabled"`
	IsIncludeTimestamps     types.Bool   `tfsdk:"is_include_timestamps"`
	HealthCheckEnabled      types.Bool   `tfsdk:"health_check_enabled"`
	HealthCheckInterval     types.Int64  `tfsdk:"health_check_interval"`
	HealthCheckTimeout      types.Int64  `tfsdk:"health_check_timeout"`
	HealthCheckRetries      types.Int64  `tfsdk:"health_check_retries"`
	HealthCheckStartPeriod  types.Int64  `tfsdk:"health_check_start_period"`
	Status                  types.String `tfsdk:"status"`
	InternalDBUrl           types.String `tfsdk:"internal_db_url"`
	InstantDeploy           types.Bool   `tfsdk:"instant_deploy"`
	DeleteBackups           types.Bool   `tfsdk:"delete_backups"`
	MaxRestartCount         types.Int64  `tfsdk:"max_restart_count"`
	RestartLimitReached     types.Bool   `tfsdk:"restart_limit_reached"`
}

// DatabaseCommonPtrs groups pointers to the core database model fields
// used by FlattenDatabaseCommon.
type DatabaseCommonPtrs struct {
	UUID, Name, Description, Image            *types.String
	ProjectUUID, ServerUUID, EnvName, EnvUUID *types.String
	IsPublic                                  *types.Bool
	PublicPort                                *types.Int64
}

// ExtFields returns a DatabaseExtendedPtrs pointing to the extended fields
// in this CommonModel.
func (m *CommonModel) ExtFields() DatabaseExtendedPtrs {
	return DatabaseExtendedPtrs{
		LimitsMemory:            &m.LimitsMemory,
		LimitsMemorySwap:        &m.LimitsMemorySwap,
		LimitsMemorySwappiness:  &m.LimitsMemorySwappiness,
		LimitsMemoryReservation: &m.LimitsMemoryReservation,
		LimitsCPUs:              &m.LimitsCPUs,
		LimitsCPUSet:            &m.LimitsCPUSet,
		LimitsCPUShares:         &m.LimitsCPUShares,
		PortsMappings:           &m.PortsMappings,
		CustomDockerRunOptions:  &m.CustomDockerRunOptions,
		PublicPortTimeout:       &m.PublicPortTimeout,
		IsLogDrainEnabled:       &m.IsLogDrainEnabled,
		IsIncludeTimestamps:     &m.IsIncludeTimestamps,
		HealthCheckEnabled:      &m.HealthCheckEnabled,
		HealthCheckInterval:     &m.HealthCheckInterval,
		HealthCheckTimeout:      &m.HealthCheckTimeout,
		HealthCheckRetries:      &m.HealthCheckRetries,
		HealthCheckStartPeriod:  &m.HealthCheckStartPeriod,
		Status:                  &m.Status,
		InternalDBUrl:           &m.InternalDBUrl,
		InstantDeploy:           &m.InstantDeploy,
		DeleteBackups:           &m.DeleteBackups,
		MaxRestartCount:         &m.MaxRestartCount,
		RestartLimitReached:     &m.RestartLimitReached,
	}
}

// CommonPtrs returns a DatabaseCommonPtrs pointing to the core fields
// in this CommonModel.
func (m *CommonModel) CommonPtrs() DatabaseCommonPtrs {
	return DatabaseCommonPtrs{
		UUID: &m.UUID, Name: &m.Name, Description: &m.Description,
		Image: &m.Image, ProjectUUID: &m.ProjectUUID,
		ServerUUID: &m.ServerUUID, EnvName: &m.EnvironmentName, EnvUUID: &m.EnvironmentUUID,
		IsPublic: &m.IsPublic, PublicPort: &m.PublicPort,
	}
}

// PopulateBaseCreateInput sets the shared fields on a CreateDatabaseBaseInput
// from the CommonModel, reducing boilerplate in each database Create method.
func PopulateBaseCreateInput(base *client.CreateDatabaseBaseInput, m *CommonModel) {
	base.ServerUUID = m.ServerUUID.ValueString()
	base.ProjectUUID = m.ProjectUUID.ValueString()
	if !m.EnvironmentName.IsNull() && !m.EnvironmentName.IsUnknown() && m.EnvironmentName.ValueString() != "" {
		base.EnvironmentName = m.EnvironmentName.ValueString()
	}
	if !m.EnvironmentUUID.IsNull() && !m.EnvironmentUUID.IsUnknown() && m.EnvironmentUUID.ValueString() != "" {
		base.EnvironmentUUID = m.EnvironmentUUID.ValueString()
	}
	flex.SetIfKnown(&base.DestinationUUID, m.DestinationUUID)
	flex.SetIfKnown(&base.Name, m.Name)
	flex.SetIfKnown(&base.Description, m.Description)
	flex.SetIfKnown(&base.Image, m.Image)
	base.IsPublic = flex.BoolValueOrNull(m.IsPublic)
	base.PublicPort = flex.Int64PtrFromFramework(m.PublicPort)
	base.InstantDeploy = flex.BoolValueOrNull(m.InstantDeploy)
	// Coolify create POST accepts limits_* on every supported version.
	// Send only non-default values so a default create body stays small.
	if flex.StringPtrNonDefault(&m.LimitsMemory, "0") {
		flex.SetIfKnown(&base.LimitsMemory, m.LimitsMemory)
	}
	if flex.StringPtrNonDefault(&m.LimitsMemorySwap, "0") {
		flex.SetIfKnown(&base.LimitsMemorySwap, m.LimitsMemorySwap)
	}
	if flex.Int64PtrNonDefault(&m.LimitsMemorySwappiness, 60) {
		base.LimitsMemorySwappiness = flex.Int64PtrFromFramework(m.LimitsMemorySwappiness)
	}
	if flex.StringPtrNonDefault(&m.LimitsMemoryReservation, "0") {
		flex.SetIfKnown(&base.LimitsMemoryReservation, m.LimitsMemoryReservation)
	}
	if flex.StringPtrNonDefault(&m.LimitsCPUs, "0") {
		flex.SetIfKnown(&base.LimitsCPUs, m.LimitsCPUs)
	}
	if flex.StringPtrConfigured(&m.LimitsCPUSet) {
		flex.SetIfKnown(&base.LimitsCPUSet, m.LimitsCPUSet)
	}
	if flex.Int64PtrNonDefault(&m.LimitsCPUShares, 1024) {
		base.LimitsCPUShares = flex.Int64PtrFromFramework(m.LimitsCPUShares)
	}
}

// CommonDatabaseAttrs returns the shared schema attributes for all database types.
func CommonDatabaseAttrs(ctx context.Context, extra map[string]schema.Attribute) map[string]schema.Attribute {
	attrs := map[string]schema.Attribute{
		"timeouts":     timeouts.Attributes(ctx, timeouts.Opts{Create: true, Delete: true}),
		"uuid":         schema.StringAttribute{MarkdownDescription: "The UUID of the database.", Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"name":         schema.StringAttribute{MarkdownDescription: "The name of the database resource. Also used as the Docker container name and internal DNS hostname for inter-container communication.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"description":  schema.StringAttribute{MarkdownDescription: "A description of the database.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"project_uuid": schema.StringAttribute{MarkdownDescription: "The UUID of the project this database belongs to. Changing a known value forces a new resource. After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.", Required: true, PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()}, Validators: []validator.String{validate.UUID()}},
		"server_uuid":  schema.StringAttribute{MarkdownDescription: "The UUID of the server to deploy the database on. Changing a known value forces a new resource. After a simple UUID import this is null, because Coolify GET does not return it. The next apply stores the configuration value in place.", Required: true, PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()}, Validators: []validator.String{validate.UUID()}},
		"destination_uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the Coolify destination (Docker network) on the server. Create-only; " +
				"changing forces a new resource. Coolify requires this when the server has multiple destinations " +
				"and ignores a mismatched value when only one destination exists. Supported on database create for " +
				"all Coolify versions this provider supports (v4.1.0+). When omitted on a multi-destination server, " +
				"the client may auto-resolve after Coolify returns the multi-destination error (prefers network " +
				"`coolify`). Manage destinations with `coolify_destination`. " +
				"Import cannot recover this value (GET does not return destination UUID). Setting it after import " +
				"stores the configuration value in place. Omit it unless you know the UUID: a wrong value is kept, " +
				"and changing a known value forces a new resource.",
			Optional:      true,
			PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()},
			Validators:    []validator.String{validate.UUID()},
		},
		"environment_name": schema.StringAttribute{MarkdownDescription: "Environment name. Defaults to `production` when `environment_uuid` is omitted. Set `environment_uuid` instead when the environment may be renamed. Changing a known name forces a new resource. Do not set both.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{flex.EnvironmentNamePlan()}},
		"environment_uuid": schema.StringAttribute{MarkdownDescription: "Environment UUID from `coolify_environment.uuid`. Create-only. Use this instead of `environment_name` so renaming the environment does not replace this database. Setting this when `environment_name` is already stored, including after import, keeps the database and drops the name from state. It does not move the database. Changing a known UUID forces a new resource. Do not set both this and `environment_name`.", Optional: true, PlanModifiers: []planmodifier.String{flex.RequiresReplaceIfKnown()}, Validators: []validator.String{validate.UUID()}},
		"image":            schema.StringAttribute{MarkdownDescription: "The Docker image to use.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"is_public":        schema.BoolAttribute{MarkdownDescription: "When `true`, exposes the database on a port accessible via the server's IP address. When `false` (default), the database is only reachable from other containers on the same Docker network. Set `public_port` to choose a specific port.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
		"public_port": schema.Int64Attribute{MarkdownDescription: "The host port to expose the database on when `is_public` is `true`. If omitted, Coolify auto-assigns an available port. Ignored when `is_public` is `false`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{
			int64validator.Between(1, 65535),
		}},
		// Resource limits
		"limits_memory":             schema.StringAttribute{MarkdownDescription: "Memory limit (e.g., `512m`, `2g`).", Optional: true, Computed: true, Default: stringdefault.StaticString("0")},
		"limits_memory_swap":        schema.StringAttribute{MarkdownDescription: "Memory swap limit (e.g., `1g`).", Optional: true, Computed: true, Default: stringdefault.StaticString("0")},
		"limits_memory_swappiness":  schema.Int64Attribute{MarkdownDescription: "Memory swappiness (0-100).", Optional: true, Computed: true, Default: int64default.StaticInt64(60)},
		"limits_memory_reservation": schema.StringAttribute{MarkdownDescription: "Memory reservation (e.g., `256m`).", Optional: true, Computed: true, Default: stringdefault.StaticString("0")},
		"limits_cpus":               schema.StringAttribute{MarkdownDescription: "CPU limit (e.g., `0.5`, `2`).", Optional: true, Computed: true, Default: stringdefault.StaticString("0")},
		"limits_cpuset":             schema.StringAttribute{MarkdownDescription: "CPU set restriction (e.g., `0-3`, `0,2`).", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"limits_cpu_shares":         schema.Int64Attribute{MarkdownDescription: "CPU shares (relative weight).", Optional: true, Computed: true, Default: int64default.StaticInt64(1024)},
		// Container/network settings
		"ports_mappings": schema.StringAttribute{
			MarkdownDescription: "Port mappings in `host:container` format, comma-separated (e.g., `8080:5432`), as stored by Coolify. Read-only. The public API does not accept this field on create or update; change it in the Coolify UI.",
			Computed:            true,
		},
		"custom_docker_run_options": schema.StringAttribute{MarkdownDescription: "Custom Docker run options passed to the container, as stored by Coolify. Read-only. The public API does not accept this field on create or update; change it in the Coolify UI.", Computed: true},
		"public_port_timeout":       schema.Int64Attribute{MarkdownDescription: "Timeout in seconds for public port allocation.", Optional: true},
		"is_log_drain_enabled":      schema.BoolAttribute{MarkdownDescription: "When `true`, sends container logs to the configured log drain. Defaults to `false`. The Coolify public API does not accept this field on create or update; set it in the Coolify UI.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
		"is_include_timestamps":     IsIncludeTimestampsAttr(),
		"health_check_enabled":      schema.BoolAttribute{MarkdownDescription: "When `true`, enables the Docker health check probe for this database container. Defaults to `true`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}},
		"health_check_interval":     schema.Int64Attribute{MarkdownDescription: "Health check interval in seconds. Minimum `1`. Defaults to `15`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{int64validator.AtLeast(1)}},
		"health_check_timeout":      schema.Int64Attribute{MarkdownDescription: "Health check timeout in seconds. Minimum `1`. Defaults to `5`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{int64validator.AtLeast(1)}},
		"health_check_retries":      schema.Int64Attribute{MarkdownDescription: "Number of consecutive health check failures before the container is considered unhealthy. Minimum `1`. Defaults to `5`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{int64validator.AtLeast(1)}},
		"health_check_start_period": schema.Int64Attribute{MarkdownDescription: "Grace period in seconds before health checks start counting failures after container start. Minimum `0`. Defaults to `5`.", Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{int64validator.AtLeast(0)}},
		"status":                    schema.StringAttribute{MarkdownDescription: "The current status of the database (e.g., `running`, `exited`).", Computed: true},
		"max_restart_count": schema.Int64Attribute{
			MarkdownDescription: "Maximum container restarts before Coolify stops the database. GET-only (not on DatabasesController create or update allow lists; set the limit in the Coolify UI). Requires Coolify >= v4.3.15 (not in tag v4.3.14). Defaults to `10` when the column exists.",
			Computed:            true,
		},
		"restart_limit_reached": schema.BoolAttribute{
			MarkdownDescription: "Whether Coolify has stopped the database because restart_count reached max_restart_count. Computed runtime status. Requires Coolify >= v4.3.15 (not in tag v4.3.14).",
			Computed:            true,
		},
		"internal_db_url": schema.StringAttribute{MarkdownDescription: "Internal connection URL for the database, accessible from other containers on the same server. Contains credentials; requires an API token with sensitive-data read permission.", Computed: true, Sensitive: true},
		"instant_deploy":  schema.BoolAttribute{MarkdownDescription: "Whether to immediately deploy the database after creation. When `true`, Coolify starts the database container right away. When `false` (default), the database is created but not started.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
		"delete_backups":  databaseDeleteBackupsAttr(),
	}
	for k, v := range extra {
		attrs[k] = v
	}
	return attrs
}

func databaseDeleteBackupsAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "On destroy, also delete this database's backups and its storage backups on the server and on S3. Requires Coolify >= v4.7.7. v4.7.6 ignores the query, so destroy fails instead of leaving the backups behind. Default `false`.",
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(false),
	}
}

// IsIncludeTimestampsAttr returns the schema attribute for is_include_timestamps,
// shared by all database types.
func IsIncludeTimestampsAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "When `true`, includes timestamps in container log output. Defaults to `false`. The Coolify public API does not accept this field on create or update; set it in the Coolify UI.",
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(false),
	}
}

// EnableSSLAttr returns the schema attribute for enable_ssl, shared by all
// database types except ClickHouse.
func EnableSSLAttr() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "When `true`, enables SSL/TLS encryption for database connections. Defaults to `false`. The Coolify public API does not accept this field on create or update; set it in the Coolify UI.",
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(false),
	}
}

// SSLModePostgresqlAttr returns the ssl_mode schema attribute for PostgreSQL.
func SSLModePostgresqlAttr() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The SSL connection mode for PostgreSQL. Only applies when `enable_ssl` is `true`. Valid values: `allow`, `prefer`, `require`, `verify-ca`, `verify-full`. The Coolify public API does not accept `ssl_mode` on create or update; set it in the Coolify UI. The provider keeps the configured value.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:          []validator.String{stringvalidator.OneOf("allow", "prefer", "require", "verify-ca", "verify-full")},
	}
}

// SSLModeMysqlAttr returns the ssl_mode schema attribute for MySQL/MariaDB.
func SSLModeMysqlAttr() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The SSL connection mode. Only applies when `enable_ssl` is `true`. Valid values: `PREFERRED`, `REQUIRED`, `VERIFY_CA`, `VERIFY_IDENTITY`. The Coolify public API does not accept `ssl_mode` on create or update; set it in the Coolify UI. The provider keeps the configured value.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:          []validator.String{stringvalidator.OneOf("PREFERRED", "REQUIRED", "VERIFY_CA", "VERIFY_IDENTITY")},
	}
}

// SSLModeMongodbAttr returns the ssl_mode schema attribute for MongoDB.
func SSLModeMongodbAttr() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The SSL connection mode for MongoDB. Only applies when `enable_ssl` is `true`. Valid values: `allow`, `prefer`, `require`, `verify-full`. The Coolify public API does not accept `ssl_mode` on create or update; set it in the Coolify UI. The provider keeps the configured value.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:          []validator.String{stringvalidator.OneOf("allow", "prefer", "require", "verify-full")},
	}
}

// ConfigureDatabase extracts the API client from provider data.
// Returns nil when ProviderData is nil (expected during early configure).
func ConfigureDatabase(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *client.Client {
	return flex.ConfigureClient(req, &resp.Diagnostics)
}

// ReadDatabase fetches a database by UUID. Returns (nil, nil) when the
// database is not found (caller should remove the resource from state).
func ReadDatabase(ctx context.Context, c *client.Client, uuid string) (*client.Database, error) {
	db, err := c.GetDatabase(ctx, uuid)
	if err != nil {
		if client.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return db, nil
}

// UpdateDatabase sends an update for the given database and reads back the
// result.
func UpdateDatabase(ctx context.Context, c *client.Client, uuid string, input client.UpdateDatabaseInput) (*client.Database, error) {
	if _, err := c.UpdateDatabase(ctx, uuid, input); err != nil {
		return nil, fmt.Errorf("updating database %s: %w", uuid, err)
	}

	db, err := c.GetDatabase(ctx, uuid)
	if err != nil {
		return nil, fmt.Errorf("reading database %s after update: %w", uuid, err)
	}
	return db, nil
}

// DeleteDatabase removes a database by UUID, silently succeeding if already
// gone.
const deletePollingErrorSummary = "Error deleting resource"

func addDeletePollingError(resp *resource.DeleteResponse, resourceType, uuid string, err error) {
	detail := fmt.Sprintf(
		"Coolify accepted deletion of %s %s, but the resource was still returned by the API when the provider stopped polling. Terraform will keep it in state.",
		resourceType,
		uuid,
	)
	if err != nil {
		detail = fmt.Sprintf("%s Delete polling failed: %s", detail, err)
	}
	resp.Diagnostics.AddError(deletePollingErrorSummary, detail)
}

func DeleteDatabase(ctx context.Context, c *client.Client, resourceType, uuid string, deleteBackups bool, t timeouts.Value, resp *resource.DeleteResponse) error {
	deleteTimeout, diags := t.Delete(ctx, 2*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	if err := c.DeleteDatabaseWithOptions(ctx, uuid, client.DeleteBackupsOptions{DeleteBackups: deleteBackups}); err != nil {
		if client.IsNotFound(err) {
			return nil
		}
		return err
	}
	gone, err := client.PollUntilDeleted(ctx, func(ctx context.Context) error { _, err := c.GetDatabase(ctx, uuid); return err })
	if err != nil || !gone {
		addDeletePollingError(resp, resourceType, uuid, err)
		return nil
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
	return nil
}

// ReadDatabaseState reads a database by UUID and calls the flatten callback.
// If the database is not found, it removes the resource from state.
func ReadDatabaseState(
	ctx context.Context,
	c *client.Client,
	resourceType string,
	uuid string,
	resp *resource.ReadResponse,
	flatten func(*client.Database),
) {
	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
	db, err := ReadDatabase(ctx, c, uuid)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Error reading %s", resourceType), fmt.Sprintf("%s %s: %s", resourceType, uuid, err))
		return
	}
	if db == nil {
		tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
		resp.State.RemoveResource(ctx)
		return
	}
	flatten(db)
}

// DeleteDatabaseState deletes a database by UUID and reports any error.
func DeleteDatabaseState(
	ctx context.Context,
	c *client.Client,
	resourceType string,
	uuid string,
	deleteBackups bool,
	t timeouts.Value,
	resp *resource.DeleteResponse,
) {
	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
	if err := DeleteDatabase(ctx, c, resourceType, uuid, deleteBackups, t, resp); err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Error deleting %s", resourceType), fmt.Sprintf("%s %s: %s", resourceType, uuid, err))
	}
}

func NormalizeCommonCreateState(m *CommonModel) {
	flex.NormalizeUnknownString(&m.Name)
	flex.NormalizeUnknownString(&m.Description)
	flex.NormalizeUnknownString(&m.EnvironmentName)
	flex.NormalizeUnknownString(&m.EnvironmentUUID)
	flex.NormalizeUnknownString(&m.Image)
	flex.NormalizeUnknownBool(&m.IsPublic)
	flex.NormalizeUnknownInt64(&m.PublicPort)
	flex.NormalizeUnknownString(&m.Status)
	NormalizeExtendedCreateUnknowns(m.ExtFields())
}

// NormalizeExtendedCreateUnknowns resolves computed extended fields that have
// no prior state on create so a failed post-create PATCH does not taint.
func NormalizeExtendedCreateUnknowns(f DatabaseExtendedPtrs) {
	if f.LimitsCPUSet != nil {
		flex.NormalizeUnknownString(f.LimitsCPUSet)
	}
	if f.HealthCheckEnabled != nil {
		flex.NormalizeUnknownBool(f.HealthCheckEnabled)
	}
	if f.HealthCheckInterval != nil {
		flex.NormalizeUnknownInt64(f.HealthCheckInterval)
	}
	if f.HealthCheckTimeout != nil {
		flex.NormalizeUnknownInt64(f.HealthCheckTimeout)
	}
	if f.HealthCheckRetries != nil {
		flex.NormalizeUnknownInt64(f.HealthCheckRetries)
	}
	if f.HealthCheckStartPeriod != nil {
		flex.NormalizeUnknownInt64(f.HealthCheckStartPeriod)
	}
	if f.InternalDBUrl != nil {
		flex.NormalizeUnknownString(f.InternalDBUrl)
	}
	if f.Status != nil {
		flex.NormalizeUnknownString(f.Status)
	}
	if f.MaxRestartCount != nil {
		flex.NormalizeUnknownInt64(f.MaxRestartCount)
	}
	if f.RestartLimitReached != nil {
		flex.NormalizeUnknownBool(f.RestartLimitReached)
	}
	// Computed-only. The create plan leaves them unknown until read-back.
	// A failed read must still store null, or Terraform rejects the partial state.
	if f.PortsMappings != nil {
		flex.NormalizeUnknownString(f.PortsMappings)
	}
	if f.CustomDockerRunOptions != nil {
		flex.NormalizeUnknownString(f.CustomDockerRunOptions)
	}
}

// RecoverCreateAfterExtendedError warns when the post-create settings PATCH
// fails. State is already saved. An error after that taints the database and
// the next apply replaces it. Refresh copies the API values, and the next
// plan sends the settings.
func RecoverCreateAfterExtendedError(uuid, label string, patchErr error, resp *resource.CreateResponse) {
	resp.Diagnostics.AddWarning(
		"Database settings were not updated",
		fmt.Sprintf("Coolify created %s %s, but the follow-up settings update failed: %s. Terraform kept the database. The next refresh reads the API values, and the next plan sends those settings.", label, uuid, patchErr),
	)
}

// AddCreateReadBackError is a thin wrapper around flex.AddCreateReadBackError
// kept for existing database package call sites.
func AddCreateReadBackError(resp *resource.CreateResponse, label, identifier string, err error) {
	if client.IsNotFound(err) {
		flex.AddCreateReadBackNotFoundError(resp, label, identifier)
		return
	}
	flex.AddCreateReadBackError(resp, label, identifier, err)
}

// ImportDatabaseState validates the import ID (simple UUID or compound) and
// sets initial state. Compound import verifies the database is listed on the
// given server so a wrong server_uuid cannot silently mis-target replace.
func ImportDatabaseState(ctx context.Context, c *client.Client, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parsed, compound, err := validate.ParseCompoundImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	if compound {
		if err := c.ValidateResourceOnServer(ctx, parsed.ServerUUID, parsed.UUID, "database"); err != nil {
			resp.Diagnostics.AddError("Invalid compound import ID", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), parsed.ProjectUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_uuid"), parsed.ServerUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), parsed.EnvironmentName)...)
	} else {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), "production")...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid"), parsed.UUID)...)
}

// DatabaseExtendedPtrs groups pointers to extended database model fields
// shared across all database types.
type DatabaseExtendedPtrs struct {
	LimitsMemory            *types.String
	LimitsMemorySwap        *types.String
	LimitsMemorySwappiness  *types.Int64
	LimitsMemoryReservation *types.String
	LimitsCPUs              *types.String
	LimitsCPUSet            *types.String
	LimitsCPUShares         *types.Int64
	PortsMappings           *types.String
	CustomDockerRunOptions  *types.String
	PublicPortTimeout       *types.Int64
	IsLogDrainEnabled       *types.Bool
	IsIncludeTimestamps     *types.Bool
	HealthCheckEnabled      *types.Bool
	HealthCheckInterval     *types.Int64
	HealthCheckTimeout      *types.Int64
	HealthCheckRetries      *types.Int64
	HealthCheckStartPeriod  *types.Int64
	EnableSSL               *types.Bool
	SSLMode                 *types.String
	Status                  *types.String
	InternalDBUrl           *types.String
	InstantDeploy           *types.Bool
	DeleteBackups           *types.Bool
	MaxRestartCount         *types.Int64
	RestartLimitReached     *types.Bool
}

// WithSSL returns a copy of the DatabaseExtendedPtrs with EnableSSL and SSLMode
// pointers set. Use this for database types that support SSL (all except ClickHouse).
func (f DatabaseExtendedPtrs) WithSSL(enableSSL *types.Bool, sslMode *types.String) DatabaseExtendedPtrs {
	f.EnableSSL = enableSSL
	f.SSLMode = sslMode
	return f
}

// flattenReadOnlyDatabaseStrings copies GET values for fields Coolify rejects
// on create and update. An empty API value clears state so a UI change is visible.
func flattenReadOnlyDatabaseStrings(db *client.Database, f DatabaseExtendedPtrs) {
	if f.PortsMappings != nil {
		*f.PortsMappings = flex.StringToFramework(db.PortsMappings)
	}
	if f.CustomDockerRunOptions != nil {
		*f.CustomDockerRunOptions = flex.StringToFramework(db.CustomDockerRunOptions)
	}
}

func preserveOrSetBool(dst *types.Bool, api bool) {
	if dst == nil {
		return
	}
	if dst.IsNull() || dst.IsUnknown() {
		*dst = types.BoolValue(api)
	}
}

// FlattenDatabaseExtended sets the extended fields shared by all database types.
// Optional-only fields use setIfConfigured to avoid "inconsistent result after
// apply" errors when the API returns defaults for unconfigured fields.
func FlattenDatabaseExtended(db *client.Database, f DatabaseExtendedPtrs) {
	// Fields with schema defaults — always set from API so import works.
	*f.LimitsMemory = flex.StringToFramework(db.LimitsMemory)
	*f.LimitsMemorySwap = flex.StringToFramework(db.LimitsMemorySwap)
	*f.LimitsMemoryReservation = flex.StringToFramework(db.LimitsMemoryReservation)
	*f.LimitsCPUs = flex.StringToFramework(db.LimitsCPUs)
	// limits_cpuset has no schema Default. Resolve unknown after create,
	// preserve user value on normal read, populate on import.
	if db.LimitsCPUSet != "" {
		*f.LimitsCPUSet = types.StringValue(db.LimitsCPUSet)
	} else if f.LimitsCPUSet.IsUnknown() {
		*f.LimitsCPUSet = types.StringNull()
	}
	*f.LimitsMemorySwappiness = flex.Int64PtrToFramework(db.LimitsMemorySwappiness)
	*f.LimitsCPUShares = flex.Int64PtrToFramework(db.LimitsCPUShares)
	flattenReadOnlyDatabaseStrings(db, f)
	flex.SetInt64IfConfigured(f.PublicPortTimeout, db.PublicPortTimeout)
	// Logging / SSL bools are not on Coolify create or update allow lists.
	// GET returns the column default, so keep a known plan value (#872).
	preserveOrSetBool(f.IsLogDrainEnabled, db.IsLogDrainEnabled)
	preserveOrSetBool(f.IsIncludeTimestamps, db.IsIncludeTimestamps)
	// Health check settings (boolean + integer with defaults — always set from API).
	if db.HealthCheckEnabled != nil {
		*f.HealthCheckEnabled = types.BoolValue(*db.HealthCheckEnabled)
	}
	*f.HealthCheckInterval = flex.Int64PtrToFramework(db.HealthCheckInterval)
	*f.HealthCheckTimeout = flex.Int64PtrToFramework(db.HealthCheckTimeout)
	*f.HealthCheckRetries = flex.Int64PtrToFramework(db.HealthCheckRetries)
	*f.HealthCheckStartPeriod = flex.Int64PtrToFramework(db.HealthCheckStartPeriod)
	if f.EnableSSL != nil {
		preserveOrSetBool(f.EnableSSL, db.EnableSSL)
	}
	if f.SSLMode != nil && (f.SSLMode.IsNull() || f.SSLMode.IsUnknown()) {
		if db.SSLMode != "" {
			*f.SSLMode = types.StringValue(db.SSLMode)
		} else {
			*f.SSLMode = types.StringNull()
		}
	}
	// Status is Computed — always set.
	*f.Status = flex.StringToFramework(db.Status)
	// Internal DB URL is Computed + Sensitive — always set from API.
	if f.InternalDBUrl != nil {
		*f.InternalDBUrl = flex.StringToFramework(db.InternalDBUrl)
	}
	// instant_deploy and delete_backups are not returned by GET.
	// Preserve a known value; default to false on import.
	preserveOrSetBool(f.InstantDeploy, false)
	preserveOrSetBool(f.DeleteBackups, false)
	if f.MaxRestartCount != nil {
		*f.MaxRestartCount = flex.Int64PtrToFramework(db.MaxRestartCount)
	}
	if f.RestartLimitReached != nil {
		if db.RestartLimitReached != nil {
			*f.RestartLimitReached = types.BoolValue(*db.RestartLimitReached)
		} else {
			*f.RestartLimitReached = types.BoolNull()
		}
	}
}

// SetUpdateExtended populates the extended fields in an UpdateDatabaseInput.
func SetUpdateExtended(input *client.UpdateDatabaseInput, f DatabaseExtendedPtrs) {
	flex.SetStrPtr(&input.LimitsMemory, *f.LimitsMemory)
	flex.SetStrPtr(&input.LimitsMemorySwap, *f.LimitsMemorySwap)
	flex.SetStrPtr(&input.LimitsMemoryReservation, *f.LimitsMemoryReservation)
	flex.SetStrPtr(&input.LimitsCPUs, *f.LimitsCPUs)
	flex.SetStrPtr(&input.LimitsCPUSet, *f.LimitsCPUSet)
	flex.SetInt64Ptr(&input.LimitsMemorySwappiness, *f.LimitsMemorySwappiness)
	flex.SetInt64Ptr(&input.LimitsCPUShares, *f.LimitsCPUShares)
	input.PublicPortTimeout = flex.Int64PtrFromFramework(*f.PublicPortTimeout)
	// is_log_drain_enabled, is_include_timestamps, enable_ssl, ssl_mode,
	// ports_mappings, and custom_docker_run_options are not on Coolify
	// PATCH $allowedFields. Sending them 422s (see #789).
	flex.SetBoolPtr(&input.HealthCheckEnabled, *f.HealthCheckEnabled)
	flex.SetInt64Ptr(&input.HealthCheckInterval, *f.HealthCheckInterval)
	flex.SetInt64Ptr(&input.HealthCheckTimeout, *f.HealthCheckTimeout)
	flex.SetInt64Ptr(&input.HealthCheckRetries, *f.HealthCheckRetries)
	flex.SetInt64Ptr(&input.HealthCheckStartPeriod, *f.HealthCheckStartPeriod)
	client.SanitizeDatabaseUpdate(input)
}

// SetUpdateExtendedDiff populates the extended fields in an UpdateDatabaseInput,
// only including fields that differ between plan and state.
func SetUpdateExtendedDiff(input *client.UpdateDatabaseInput, plan, state DatabaseExtendedPtrs) {
	input.LimitsMemory = flex.StringIfChanged(*plan.LimitsMemory, *state.LimitsMemory)
	input.LimitsMemorySwap = flex.StringIfChanged(*plan.LimitsMemorySwap, *state.LimitsMemorySwap)
	input.LimitsMemoryReservation = flex.StringIfChanged(*plan.LimitsMemoryReservation, *state.LimitsMemoryReservation)
	input.LimitsCPUs = flex.StringIfChanged(*plan.LimitsCPUs, *state.LimitsCPUs)
	input.LimitsCPUSet = flex.StringIfChanged(*plan.LimitsCPUSet, *state.LimitsCPUSet)
	input.LimitsMemorySwappiness = flex.Int64IfChanged(*plan.LimitsMemorySwappiness, *state.LimitsMemorySwappiness)
	input.LimitsCPUShares = flex.Int64IfChanged(*plan.LimitsCPUShares, *state.LimitsCPUShares)
	input.PublicPortTimeout = flex.Int64IfChanged(*plan.PublicPortTimeout, *state.PublicPortTimeout)
	input.HealthCheckEnabled = flex.BoolIfChanged(*plan.HealthCheckEnabled, *state.HealthCheckEnabled)
	input.HealthCheckInterval = flex.Int64IfChanged(*plan.HealthCheckInterval, *state.HealthCheckInterval)
	input.HealthCheckTimeout = flex.Int64IfChanged(*plan.HealthCheckTimeout, *state.HealthCheckTimeout)
	input.HealthCheckRetries = flex.Int64IfChanged(*plan.HealthCheckRetries, *state.HealthCheckRetries)
	input.HealthCheckStartPeriod = flex.Int64IfChanged(*plan.HealthCheckStartPeriod, *state.HealthCheckStartPeriod)
	client.SanitizeDatabaseUpdate(input)
}

// HasExtendedFields returns true if any extended field is configured (not
// null/unknown), indicating an Update is needed after Create.
func HasExtendedFields(f DatabaseExtendedPtrs) bool {
	return flex.StringPtrNonDefault(f.LimitsMemory, "0") || flex.StringPtrNonDefault(f.LimitsMemorySwap, "0") ||
		flex.StringPtrNonDefault(f.LimitsMemoryReservation, "0") || flex.StringPtrNonDefault(f.LimitsCPUs, "0") ||
		flex.StringPtrConfigured(f.LimitsCPUSet) ||
		flex.Int64PtrNonDefault(f.LimitsMemorySwappiness, 60) || flex.Int64PtrNonDefault(f.LimitsCPUShares, 1024) ||
		flex.Int64PtrConfigured(f.PublicPortTimeout) ||
		flex.BoolPtrNonDefault(f.HealthCheckEnabled, true) ||
		flex.Int64PtrNonDefault(f.HealthCheckInterval, 15) ||
		flex.Int64PtrNonDefault(f.HealthCheckTimeout, 5) ||
		flex.Int64PtrNonDefault(f.HealthCheckRetries, 5) ||
		flex.Int64PtrNonDefault(f.HealthCheckStartPeriod, 5)
}

// FlattenDatabaseCommon sets the fields shared by all database resource types.
func FlattenDatabaseCommon(db *client.Database, f DatabaseCommonPtrs) {
	*f.UUID = types.StringValue(db.UUID)
	*f.Name = types.StringValue(db.Name)
	*f.Image = flex.StringToFramework(db.Image)
	*f.IsPublic = types.BoolValue(db.IsPublic)
	*f.PublicPort = flex.Int64PtrToFramework(db.PublicPort)
	*f.Description = flex.StringFromAPI(db.Description, *f.Description)
	if db.ProjectUUID != "" {
		*f.ProjectUUID = types.StringValue(db.ProjectUUID)
	}
	if db.ServerUUID != "" {
		*f.ServerUUID = types.StringValue(db.ServerUUID)
	}
	// GET may include the environment's current name. Copy it only when this
	// resource is not addressed by UUID. Copying the name back while a UUID
	// is stored would clear it again on every plan.
	if db.EnvironmentName != "" && (f.EnvUUID == nil || !flex.KnownNonEmpty(*f.EnvUUID)) {
		*f.EnvName = flex.StringToFramework(db.EnvironmentName)
	}
}

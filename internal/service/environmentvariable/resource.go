package environmentvariable

import (
	"context"
	"fmt"
	"regexp"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = &environmentVariableResource{}
	_ resource.ResourceWithConfigure      = &environmentVariableResource{}
	_ resource.ResourceWithImportState    = &environmentVariableResource{}
	_ resource.ResourceWithModifyPlan     = &environmentVariableResource{}
	_ resource.ResourceWithValidateConfig = &environmentVariableResource{}
)

// environmentVariableResource manages a single environment variable on an
// application, service, or database.
type environmentVariableResource struct {
	client *client.Client
}

// environmentVariableResourceModel maps the resource schema to Go types.
type environmentVariableResourceModel struct {
	UUID               types.String `tfsdk:"uuid"`
	ApplicationUUID    types.String `tfsdk:"application_uuid"`
	ServiceUUID        types.String `tfsdk:"service_uuid"`
	DatabaseUUID       types.String `tfsdk:"database_uuid"`
	Key                types.String `tfsdk:"key"`
	Value              types.String `tfsdk:"value"`
	IsPreview          types.Bool   `tfsdk:"is_preview"`
	IsBuild            types.Bool   `tfsdk:"is_build"`
	IsRuntime          types.Bool   `tfsdk:"is_runtime"`
	IsLiteral          types.Bool   `tfsdk:"is_literal"`
	IsMultiline        types.Bool   `tfsdk:"is_multiline"`
	IsShownOnce        types.Bool   `tfsdk:"is_shown_once"`
	Comment            types.String `tfsdk:"comment"`
	ComposeServices    types.List   `tfsdk:"compose_services"`
	CopyValueToPreview types.Bool   `tfsdk:"copy_value_to_preview"`
}

// NewResource returns a new environmentVariableResource instance.
func NewResource() resource.Resource {
	return &environmentVariableResource{}
}

func (r *environmentVariableResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment_variable"
}

func (r *environmentVariableResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an environment variable on a Coolify application, service, or database. " +
			"On create, if Coolify has already created the same key on the selected parent (for example, from a Docker Compose service), the provider adopts and reconciles that variable.\n\n" +
			"~> **Note:** Each instance requires a List API call to read because the Coolify API does not " +
			"provide a singular GET endpoint for environment variables. Large numbers of these resources " +
			"on a single parent resource may cause slower plan/apply times due to this API limitation.\n\n" +
			"`is_build` and `is_runtime` are **application-only** (Coolify `is_buildtime` / `is_runtime`). " +
			"`is_literal`, `is_multiline`, and `comment` are supported for applications, services, and databases. " +
			"`compose_services` and `copy_value_to_preview` require Coolify >= v4.8.0 and an application.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the environment variable.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"application_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the application to set the variable on. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(
						path.MatchRoot("service_uuid"),
						path.MatchRoot("database_uuid"),
					),
					validate.UUID(),
				},
			},
			"service_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the service to set the variable on. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"database_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the database to set the variable on. Exactly one of `application_uuid`, `service_uuid`, or `database_uuid` must be provided. Changing this forces a new resource.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{validate.UUID()},
			},
			"key": schema.StringAttribute{
				MarkdownDescription: "The name of the environment variable (must be a valid shell variable name). Changing the key forces replacement.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`), "must be a valid environment variable name (letters, digits, underscores; cannot start with a digit)"),
				},
			},
			"value": schema.StringAttribute{
				MarkdownDescription: "The value of the environment variable.",
				Required:            true,
				Sensitive:           true,
			},
			"is_preview": schema.BoolAttribute{
				MarkdownDescription: "Whether this variable is stored for preview deployments. Coolify keeps preview and non-preview values as separate application rows. Changing this switches to the other row in place. `true` on a service or database is rejected because Coolify does not save it there.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"is_build": schema.BoolAttribute{
				MarkdownDescription: "Whether this variable is available at build time (Coolify `is_buildtime`). Supported only for application-scoped environment variables. If omitted during create, Coolify defaults application env vars to `true`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_runtime": schema.BoolAttribute{
				MarkdownDescription: "Whether this variable is available at container runtime (Coolify `is_runtime`). Supported only for application-scoped environment variables. If omitted during create, Coolify defaults application env vars to `true`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_literal": schema.BoolAttribute{
				MarkdownDescription: "Whether the value is treated as a literal (no Coolify escaping/expansion). Defaults to `false` when omitted on create.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_shown_once": schema.BoolAttribute{
				MarkdownDescription: "Whether the value is revealed only once in the Coolify UI (sensitive-style display). Coolify stores `false` when the field is omitted on create. Omit it later to keep the stored value. A saved `true` stays locked: the provider rejects a later `false`, because Coolify would keep `true` and the plan would never settle.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_multiline": schema.BoolAttribute{
				MarkdownDescription: "Whether the value is multiline. Defaults to `false` when omitted on create.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"comment": schema.StringAttribute{
				MarkdownDescription: "Optional human-readable comment for the environment variable (max 256 characters on Coolify).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:          []validator.String{stringvalidator.LengthAtMost(256)},
			},
			"compose_services": schema.ListAttribute{
				MarkdownDescription: "Docker Compose services that receive this variable. An empty list means every service. Only for application environment variables. Requires Coolify >= v4.8.0. On older instances the provider keeps the value in state and does not send it.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"copy_value_to_preview": schema.BoolAttribute{
				MarkdownDescription: "Only for a new production application variable. False leaves the preview copy empty. True or omitted uses the application's use_production_values_in_previews setting. Not sent on update. Requires Coolify >= v4.8.0. The API does not return this value.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *environmentVariableResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *environmentVariableResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config environmentVariableResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Application-only flags: is_build and is_runtime.
	appOnly := []struct {
		attr path.Path
		val  types.Bool
		name string
		api  string
	}{
		{path.Root("is_build"), config.IsBuild, "is_build", "is_buildtime"},
		{path.Root("is_runtime"), config.IsRuntime, "is_runtime", "is_runtime"},
	}

	for _, f := range appOnly {
		if f.val.IsNull() || f.val.IsUnknown() {
			continue
		}
		if !config.ApplicationUUID.IsNull() && !config.ApplicationUUID.IsUnknown() {
			continue
		}
		if !config.ServiceUUID.IsNull() && !config.ServiceUUID.IsUnknown() {
			resp.Diagnostics.AddAttributeError(
				f.attr,
				"Unsupported environment variable scope",
				fmt.Sprintf("`%s` is only supported for application-scoped environment variables because Coolify does not persist `%s` for services.", f.name, f.api),
			)
		}
		if !config.DatabaseUUID.IsNull() && !config.DatabaseUUID.IsUnknown() {
			resp.Diagnostics.AddAttributeError(
				f.attr,
				"Unsupported environment variable scope",
				fmt.Sprintf("`%s` is only supported for application-scoped environment variables because Coolify does not persist `%s` for databases.", f.name, f.api),
			)
		}
	}
	rejectPreviewOutsideApplication(&config, &resp.Diagnostics)
	rejectCoolify48EnvOutsideApplication(&config, &resp.Diagnostics)
}

// rejectPreviewOutsideApplication stops is_preview=true on a service or
// database. Coolify's service and database env writes do not save the flag,
// so the next read returns false and the plan never settles.
func rejectPreviewOutsideApplication(config *environmentVariableResourceModel, diags *diag.Diagnostics) {
	if diags == nil || config == nil {
		return
	}
	if config.IsPreview.IsNull() || config.IsPreview.IsUnknown() || !config.IsPreview.ValueBool() {
		return
	}
	// Unknown is still set. service_uuid = coolify_service.svc.uuid is a
	// service during validate, and Coolify will not store is_preview there.
	// An unknown application_uuid with the other parents null is an application.
	appSet := !config.ApplicationUUID.IsNull()
	svcSet := !config.ServiceUUID.IsNull()
	dbSet := !config.DatabaseUUID.IsNull()
	if appSet && !svcSet && !dbSet {
		return
	}
	if !svcSet && !dbSet {
		return
	}
	scope := "services"
	if dbSet && !svcSet {
		scope = "databases"
	}
	diags.AddAttributeError(
		path.Root("is_preview"),
		"Unsupported environment variable scope",
		fmt.Sprintf("`is_preview` is only stored for application environment variables. Coolify does not save it for %s.", scope),
	)
}

// parentUUIDKnown reports a UUID the config has set to a concrete value.
func parentUUIDKnown(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueString() != ""
}

// parentLabel returns a user-friendly singular label for the API slug.
func parentLabel(slug string) string {
	switch slug {
	case "applications":
		return "application"
	case "services":
		return "service"
	case "databases":
		return "database"
	default:
		return slug
	}
}

func rejectCoolify48EnvOutsideApplication(config *environmentVariableResourceModel, diags *diag.Diagnostics) {
	if diags == nil || config == nil || applicationScoped(config) {
		return
	}
	if composeConfigured(config.ComposeServices) {
		diags.AddAttributeError(path.Root("compose_services"), "Unsupported environment variable scope", "`compose_services` is only stored for application environment variables.")
	}
	if !config.CopyValueToPreview.IsNull() && !config.CopyValueToPreview.IsUnknown() {
		diags.AddAttributeError(path.Root("copy_value_to_preview"), "Unsupported environment variable scope", "`copy_value_to_preview` is only stored for application environment variables.")
	}
}

func applicationScoped(config *environmentVariableResourceModel) bool {
	return !config.ApplicationUUID.IsNull() && config.ServiceUUID.IsNull() && config.DatabaseUUID.IsNull()
}

func composeConfigured(v types.List) bool {
	return !v.IsNull() && !v.IsUnknown()
}

func warnEnvCoolify48(c *client.Client, plan environmentVariableResourceModel, diags *diag.Diagnostics) {
	if diags == nil || (c != nil && c.SupportsCoolify48()) {
		return
	}
	if !composeConfigured(plan.ComposeServices) && (plan.CopyValueToPreview.IsNull() || plan.CopyValueToPreview.IsUnknown()) {
		return
	}
	ver := "unknown"
	if c != nil && c.CoolifyVersion != "" {
		ver = c.CoolifyVersion
	}
	diags.AddWarning(
		"Coolify version cannot write environment variable preview fields",
		fmt.Sprintf("This Coolify instance (%s) is older than v4.8.0. compose_services and copy_value_to_preview stay in state and are not sent.", ver),
	)
}

func composeServicesList(ctx context.Context, values []string) types.List {
	list, err := types.ListValueFrom(ctx, types.StringType, values)
	if err != nil {
		return types.ListNull(types.StringType)
	}
	return list
}

// applyComposeServices keeps the configured order when GET returns the same
// names. Coolify stores a JSON array, so a later read can reorder it.
func applyComposeServices(ctx context.Context, api []string, dst *types.List) {
	if dst == nil {
		return
	}
	if api == nil {
		if dst.IsUnknown() {
			*dst = types.ListNull(types.StringType)
		}
		return
	}
	if dst.IsNull() || dst.IsUnknown() || !sameComposeServiceSet(ctx, *dst, api) {
		*dst = composeServicesList(ctx, api)
	}
}

func sameComposeServiceSet(ctx context.Context, configured types.List, api []string) bool {
	var names []string
	if diags := configured.ElementsAs(ctx, &names, false); diags.HasError() {
		return false
	}
	if len(names) != len(api) {
		return false
	}
	counts := make(map[string]int, len(api))
	for _, name := range api {
		counts[name]++
	}
	for _, name := range names {
		n := counts[name]
		if n == 0 {
			return false
		}
		counts[name] = n - 1
	}
	return true
}

func parentTypeAndUUID(m *environmentVariableResourceModel) (string, string, bool) {
	if !m.ApplicationUUID.IsNull() && !m.ApplicationUUID.IsUnknown() {
		return "applications", m.ApplicationUUID.ValueString(), true
	}
	if !m.ServiceUUID.IsNull() && !m.ServiceUUID.IsUnknown() {
		return "services", m.ServiceUUID.ValueString(), true
	}
	if !m.DatabaseUUID.IsNull() && !m.DatabaseUUID.IsUnknown() {
		return "databases", m.DatabaseUUID.ValueString(), true
	}
	return "", "", false
}

func boolPtrIfKnown(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}

func boolPtrKnownOrDefault(v types.Bool, def bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return &def
	}
	b := v.ValueBool()
	return &b
}

func stringPtrIfKnown(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// writeOptsFromPlan builds create/update opts. Application-only flags are
// only set for applications. Shared flags apply to all parents.
// forUpdate must be true on PATCH: Coolify application update uses
// is_literal ?? false and assigns is_multiline without has(), so omitting
// those keys would clear them.
func writeOptsFromPlan(ctx context.Context, parentType string, plan *environmentVariableResourceModel, forUpdate bool) *client.EnvVarWriteOpts {
	opts := &client.EnvVarWriteOpts{
		Comment:     stringPtrIfKnown(plan.Comment),
		IsShownOnce: boolPtrIfKnown(plan.IsShownOnce),
	}
	if forUpdate && parentType == "applications" {
		opts.IsLiteral = boolPtrKnownOrDefault(plan.IsLiteral, false)
		opts.IsMultiline = boolPtrKnownOrDefault(plan.IsMultiline, false)
		opts.IsShownOnce = boolPtrKnownOrDefault(plan.IsShownOnce, false)
	} else {
		opts.IsLiteral = boolPtrIfKnown(plan.IsLiteral)
		opts.IsMultiline = boolPtrIfKnown(plan.IsMultiline)
	}
	if parentType == "applications" {
		opts.IsBuild = boolPtrIfKnown(plan.IsBuild)
		opts.IsRuntime = boolPtrIfKnown(plan.IsRuntime)
		opts.ComposeServices = stringSliceIfKnown(ctx, plan.ComposeServices)
		if !forUpdate {
			opts.CopyValueToPreview = boolPtrIfKnown(plan.CopyValueToPreview)
		}
	}
	return opts
}

func stringSliceIfKnown(ctx context.Context, v types.List) *[]string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	var out []string
	if err := v.ElementsAs(ctx, &out, false); err != nil {
		return nil
	}
	return &out
}

// applyCreateDefaults fills Optional+Computed fields after create when the
// user omitted them (Coolify defaults).
func applyCreateDefaults(parentType string, plan *environmentVariableResourceModel) {
	if plan.IsPreview.IsNull() || plan.IsPreview.IsUnknown() {
		plan.IsPreview = types.BoolValue(false)
	}
	if parentType == "applications" {
		if plan.IsBuild.IsNull() || plan.IsBuild.IsUnknown() {
			plan.IsBuild = types.BoolValue(true)
		}
		if plan.IsRuntime.IsNull() || plan.IsRuntime.IsUnknown() {
			plan.IsRuntime = types.BoolValue(true)
		}
	} else {
		// App-only attributes are not managed for service/database.
		// Coolify model defaults both to true, but the provider surface
		// treats them as false (ValidateConfig rejects user sets).
		plan.IsBuild = types.BoolValue(false)
		plan.IsRuntime = types.BoolValue(false)
	}
	if plan.IsLiteral.IsNull() || plan.IsLiteral.IsUnknown() {
		plan.IsLiteral = types.BoolValue(false)
	}
	if plan.IsMultiline.IsNull() || plan.IsMultiline.IsUnknown() {
		plan.IsMultiline = types.BoolValue(false)
	}
	if plan.IsShownOnce.IsNull() || plan.IsShownOnce.IsUnknown() {
		plan.IsShownOnce = types.BoolValue(false)
	}
	if plan.Comment.IsNull() || plan.Comment.IsUnknown() {
		plan.Comment = types.StringValue("")
	}
	normalizeEnv48Defaults(plan)
}

func normalizeEnv48Defaults(plan *environmentVariableResourceModel) {
	if plan.ComposeServices.IsNull() || plan.ComposeServices.IsUnknown() {
		plan.ComposeServices = types.ListNull(types.StringType)
	}
	if plan.CopyValueToPreview.IsUnknown() {
		plan.CopyValueToPreview = types.BoolNull()
	}
}

func flattenEnvToModel(ctx context.Context, parentType string, ev client.EnvironmentVariable, state *environmentVariableResourceModel) {
	priorValue := ""
	if !state.Value.IsNull() && !state.Value.IsUnknown() {
		priorValue = state.Value.ValueString()
	}
	state.Key = types.StringValue(ev.Key)
	state.Value = types.StringValue(client.PreserveEnvVarValue(ev.Value, priorValue))
	state.IsPreview = types.BoolValue(ev.IsPreview)
	if parentType == "applications" {
		state.IsBuild = types.BoolValue(ev.IsBuild)
		state.IsRuntime = types.BoolValue(ev.IsRuntime)
	} else {
		// Ignore Coolify model defaults (true/true); keep provider semantics.
		state.IsBuild = types.BoolValue(false)
		state.IsRuntime = types.BoolValue(false)
	}
	state.IsLiteral = types.BoolValue(ev.IsLiteral)
	state.IsMultiline = types.BoolValue(ev.IsMultiline)
	state.IsShownOnce = types.BoolValue(ev.IsShownOnce)
	state.Comment = types.StringValue(ev.Comment)
	applyComposeServices(ctx, ev.ComposeServices, &state.ComposeServices)
	if state.CopyValueToPreview.IsUnknown() {
		state.CopyValueToPreview = types.BoolNull()
	}
}

func (r *environmentVariableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_environment_variable"})

	parentType, parentUUID, ok := parentTypeAndUUID(&plan)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	isPreview := false
	if !plan.IsPreview.IsNull() && !plan.IsPreview.IsUnknown() {
		isPreview = plan.IsPreview.ValueBool()
	}

	ev := client.EnvironmentVariable{
		Key:       plan.Key.ValueString(),
		Value:     plan.Value.ValueString(),
		IsPreview: isPreview,
	}
	warnEnvCoolify48(r.client, plan, &resp.Diagnostics)
	opts := writeOptsFromPlan(ctx, parentType, &plan, false)

	createResp, err := r.client.CreateEnvVar(ctx, parentType, parentUUID, ev, opts)
	adopted := false
	if err != nil {
		createErr := err
		var reconcileErr error
		adopted, reconcileErr = r.adoptExistingEnvVar(ctx, parentType, parentUUID, &plan, createErr)
		if reconcileErr != nil {
			resp.Diagnostics.AddError("Error reconciling existing environment variable", fmt.Sprintf("%s %s env var %s: %s", parentLabel(parentType), parentUUID, plan.Key.ValueString(), reconcileErr))
			return
		}
		if !adopted {
			resp.Diagnostics.AddError("Error creating environment variable", fmt.Sprintf("env var %s: %s", plan.Key.ValueString(), createErr))
			return
		}
	} else {
		plan.UUID = types.StringValue(createResp.UUID)
	}

	if !adopted {
		// Known plan values are preserved; null/unknown get Coolify defaults.
		applyCreateDefaults(parentType, &plan)
		plan.IsPreview = types.BoolValue(isPreview)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": plan.UUID.ValueString()})
}

func (r *environmentVariableResource) adoptExistingEnvVar(ctx context.Context, parentType, parentUUID string, plan *environmentVariableResourceModel, createErr error) (bool, error) {
	if !client.IsConflict(createErr) || !client.APIMessageContains(createErr, "Environment variable already exists") {
		return false, nil
	}

	envVars, err := r.client.ListEnvVars(ctx, parentType, parentUUID)
	if err != nil {
		return true, fmt.Errorf("listing existing variables: %w", err)
	}

	isPreview := !plan.IsPreview.IsNull() && !plan.IsPreview.IsUnknown() && plan.IsPreview.ValueBool()
	var existing *client.EnvironmentVariable
	for i := range envVars {
		if envVars[i].Key == plan.Key.ValueString() && envVars[i].IsPreview == isPreview && envVars[i].UUID != "" {
			existing = &envVars[i]
			break
		}
	}
	if existing == nil {
		return false, nil
	}

	applyCreateDefaults(parentType, plan)
	if !envVarMatchesPlan(ctx, parentType, *existing, plan) {
		written := client.EnvironmentVariable{
			Key:       plan.Key.ValueString(),
			Value:     plan.Value.ValueString(),
			IsPreview: isPreview,
		}
		if err := r.client.UpdateEnvVar(ctx, parentType, parentUUID, written, writeOptsFromPlan(ctx, parentType, plan, true)); err != nil {
			return true, fmt.Errorf("updating existing variable %s: %w", existing.UUID, err)
		}

		envVars, err = r.client.ListEnvVars(ctx, parentType, parentUUID)
		if err != nil {
			return true, fmt.Errorf("reading reconciled variable: %w", err)
		}
		updated, found := client.FindEnvVarByUUID(envVars, existing.UUID)
		if !found {
			return true, fmt.Errorf("variable %s disappeared after update", plan.Key.ValueString())
		}
		existing = &updated
	}

	plan.UUID = types.StringValue(existing.UUID)
	flattenEnvToModel(ctx, parentType, *existing, plan)
	return true, nil
}

func envVarMatchesPlan(ctx context.Context, parentType string, existing client.EnvironmentVariable, plan *environmentVariableResourceModel) bool {
	if existing.Value != plan.Value.ValueString() ||
		existing.IsPreview != plan.IsPreview.ValueBool() ||
		existing.IsLiteral != plan.IsLiteral.ValueBool() ||
		existing.IsMultiline != plan.IsMultiline.ValueBool() ||
		existing.IsShownOnce != plan.IsShownOnce.ValueBool() ||
		existing.Comment != plan.Comment.ValueString() {
		return false
	}
	if parentType == "applications" {
		if existing.IsBuild != plan.IsBuild.ValueBool() || existing.IsRuntime != plan.IsRuntime.ValueBool() {
			return false
		}
		if !plan.ComposeServices.IsNull() && !plan.ComposeServices.IsUnknown() &&
			!sameComposeServiceSet(ctx, plan.ComposeServices, existing.ComposeServices) {
			return false
		}
	}
	return true
}

func (r *environmentVariableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": state.UUID.ValueString()})

	parentType, parentUUID, ok := parentTypeAndUUID(&state)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	envVars, err := r.client.ListEnvVars(ctx, parentType, parentUUID)
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": state.UUID.ValueString()})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading environment variables", fmt.Sprintf("%s %s env var %s: %s", parentLabel(parentType), parentUUID, state.UUID.ValueString(), err))
		return
	}

	ev, found := client.FindEnvVarByUUID(envVars, state.UUID.ValueString())
	if !found {
		tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": state.UUID.ValueString()})
		resp.State.RemoveResource(ctx)
		return
	}

	flattenEnvToModel(ctx, parentType, ev, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *environmentVariableResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.Config.Raw.IsNull() {
		return
	}
	var state, plan, config environmentVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rejectShownOnceUnlock(state.IsShownOnce, config.IsShownOnce, &resp.Diagnostics)
	// uuid normally stays put. A preview switch stores a different Coolify
	// row, so the plan must not promise the previous uuid.
	if parentUUIDKnown(plan.ApplicationUUID) && previewFlagChanged(state.IsPreview, plan.IsPreview) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("uuid"), types.StringUnknown())...)
	}
}

// rejectShownOnceUnlock stops a plan that sets is_shown_once from true to
// false. Coolify's saving hook writes true back, so storing false here
// makes every later plan repeat the same change.
func rejectShownOnceUnlock(stateShown, configShown types.Bool, diags *diag.Diagnostics) {
	if diags == nil || stateShown.IsNull() || stateShown.IsUnknown() || !stateShown.ValueBool() {
		return
	}
	if configShown.IsNull() || configShown.IsUnknown() || configShown.ValueBool() {
		return
	}
	diags.AddAttributeError(
		path.Root("is_shown_once"),
		"Environment variable stays locked",
		"Coolify keeps `is_shown_once` true once it is saved, so a later false does not reveal the value. Remove `is_shown_once = false`, or omit the attribute.",
	)
}

func (r *environmentVariableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior environmentVariableResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": plan.UUID.ValueString()})

	parentType, parentUUID, ok := parentTypeAndUUID(&plan)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	// Coolify copies each non-preview application variable into a preview
	// row. POST of that flag then returns 409. Switch rows before deleting
	// the one this resource stored, so a failed create leaves the original.
	if parentType == "applications" && previewFlagChanged(prior.IsPreview, plan.IsPreview) {
		if err := r.adoptOrCreatePreviewRow(ctx, parentUUID, prior.UUID.ValueString(), &plan); err != nil {
			resp.Diagnostics.AddError("Error updating environment variable", fmt.Sprintf("%s %s env var %s: %s", parentLabel(parentType), parentUUID, plan.Key.ValueString(), err))
			return
		}
		applyCreateDefaults(parentType, &plan)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	// On update, plan values are known (UseStateForUnknown / user input).
	ev := client.EnvironmentVariable{
		Key:       plan.Key.ValueString(),
		Value:     plan.Value.ValueString(),
		IsPreview: plan.IsPreview.ValueBool(),
	}
	warnEnvCoolify48(r.client, plan, &resp.Diagnostics)
	opts := writeOptsFromPlan(ctx, parentType, &plan, true)

	if err := r.client.UpdateEnvVar(ctx, parentType, parentUUID, ev, opts); err != nil {
		resp.Diagnostics.AddError("Error updating environment variable", fmt.Sprintf("%s %s env var %s: %s", parentLabel(parentType), parentUUID, plan.UUID.ValueString(), err))
		return
	}

	// Ensure Optional+Computed values are known in state after update.
	applyCreateDefaults(parentType, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func previewFlagChanged(prior, next types.Bool) bool {
	if prior.IsNull() || prior.IsUnknown() || next.IsNull() || next.IsUnknown() {
		return false
	}
	return prior.ValueBool() != next.ValueBool()
}

// adoptOrCreatePreviewRow points state at the application row for the
// planned is_preview flag, then deletes the previous row. The destination
// row often already exists because Coolify inserts a preview twin.
func (r *environmentVariableResource) adoptOrCreatePreviewRow(ctx context.Context, parentUUID, oldUUID string, plan *environmentVariableResourceModel) error {
	want := plan.IsPreview.ValueBool()
	key := plan.Key.ValueString()
	envs, err := r.client.ListEnvVars(ctx, "applications", parentUUID)
	if err != nil {
		return err
	}
	twinUUID := ""
	for _, ev := range envs {
		if ev.Key == key && ev.IsPreview == want && ev.UUID != "" && ev.UUID != oldUUID {
			twinUUID = ev.UUID
			break
		}
	}
	written := client.EnvironmentVariable{Key: key, Value: plan.Value.ValueString(), IsPreview: want}
	if twinUUID != "" {
		if err := r.client.UpdateEnvVar(ctx, "applications", parentUUID, written, writeOptsFromPlan(ctx, "applications", plan, true)); err != nil {
			return err
		}
		plan.UUID = types.StringValue(twinUUID)
	} else {
		created, err := r.client.CreateEnvVar(ctx, "applications", parentUUID, written, writeOptsFromPlan(ctx, "applications", plan, false))
		if err != nil {
			return err
		}
		plan.UUID = types.StringValue(created.UUID)
	}
	newUUID := plan.UUID.ValueString()
	if oldUUID != "" && oldUUID != newUUID {
		if err := r.client.DeleteEnvVar(ctx, "applications", parentUUID, oldUUID); err != nil && !client.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func (r *environmentVariableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentVariableResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": state.UUID.ValueString()})

	parentType, parentUUID, ok := parentTypeAndUUID(&state)
	if !ok {
		resp.Diagnostics.AddError("Configuration Error", "One of application_uuid, service_uuid, or database_uuid must be set")
		return
	}

	if err := r.client.DeleteEnvVar(ctx, parentType, parentUUID, state.UUID.ValueString()); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting environment variable", fmt.Sprintf("%s %s env var %s: %s", parentLabel(parentType), parentUUID, state.UUID.ValueString(), err))
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": "coolify_environment_variable", "uuid": state.UUID.ValueString()})
}

func (r *environmentVariableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	validate.ImportParentChild(ctx, req, resp,
		[]string{"application", "service", "database"}, "env variable")
}

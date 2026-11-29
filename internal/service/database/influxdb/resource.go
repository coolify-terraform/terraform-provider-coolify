package influxdb

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	dbcommon "github.com/coolify-terraform/terraform-provider-coolify/internal/service/database"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	influxIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)
	influxPassword   = regexp.MustCompile(`^[A-Za-z0-9!@#%^*()_+\-=\[\]{}:,.?/~]+$`)
)

const influxVersionDetail = "Requires Coolify >= v4.8.0. Coolify applies these values only before the first start. Omit them to keep Coolify's generated values."

var (
	_ resource.Resource                = &res{}
	_ resource.ResourceWithConfigure   = &res{}
	_ resource.ResourceWithImportState = &res{}
)

type res struct{ client *client.Client }
type model struct {
	dbcommon.CommonModel
	// Type-specific. Coolify applies these only before the first start.
	InfluxdbAdminUser     types.String `tfsdk:"influxdb_admin_user"`
	InfluxdbAdminPassword types.String `tfsdk:"influxdb_admin_password"`
	InfluxdbAdminToken    types.String `tfsdk:"influxdb_admin_token"`
	InfluxdbOrg           types.String `tfsdk:"influxdb_org"`
	InfluxdbBucket        types.String `tfsdk:"influxdb_bucket"`
}

func NewResource() resource.Resource { return &res{} }
func (r *res) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_influxdb"
}
func (r *res) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	idRule := []validator.String{stringvalidator.RegexMatches(influxIdentifier, "must start with a letter or underscore and contain only letters, digits, and underscores")}
	secretRule := []validator.String{stringvalidator.LengthAtMost(128), stringvalidator.RegexMatches(influxPassword, "contains a character Coolify does not allow in a database password")}
	resp.Schema = schema.Schema{MarkdownDescription: "Manages an InfluxDB database on Coolify. Requires Coolify >= v4.8.0.", Attributes: dbcommon.CommonDatabaseAttrs(ctx, map[string]schema.Attribute{
		"influxdb_admin_user":     schema.StringAttribute{MarkdownDescription: "InfluxDB admin user. Coolify's default is `influx`. " + influxVersionDetail, Optional: true, Computed: true, PlanModifiers: keep, Validators: idRule},
		"influxdb_admin_password": schema.StringAttribute{MarkdownDescription: "InfluxDB admin password. Coolify generates one when this is omitted. " + influxVersionDetail, Optional: true, Computed: true, Sensitive: true, PlanModifiers: keep, Validators: secretRule},
		"influxdb_admin_token":    schema.StringAttribute{MarkdownDescription: "InfluxDB admin API token. Coolify generates one when this is omitted. " + influxVersionDetail, Optional: true, Computed: true, Sensitive: true, PlanModifiers: keep, Validators: secretRule},
		"influxdb_org":            schema.StringAttribute{MarkdownDescription: "InfluxDB organization. Coolify's default is `coolify`. " + influxVersionDetail, Optional: true, Computed: true, PlanModifiers: keep, Validators: idRule},
		"influxdb_bucket":         schema.StringAttribute{MarkdownDescription: "InfluxDB bucket. Coolify's default is `coolify`. Backups use this bucket as the database name. " + influxVersionDetail, Optional: true, Computed: true, PlanModifiers: keep, Validators: idRule},
	})}
}
func (r *res) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = dbcommon.ConfigureDatabase(req, resp)
}
func (r *res) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var p model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &p)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := rejectInfluxBefore48(r.client); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot create InfluxDB", err.Error())
		return
	}
	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_database_influxdb"})

	createTimeout, diags := p.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()
	var in client.CreateInfluxdbInput
	dbcommon.PopulateBaseCreateInput(&in.CreateDatabaseBaseInput, &p.CommonModel)
	flex.SetIfKnown(&in.InfluxdbAdminUser, p.InfluxdbAdminUser)
	flex.SetIfKnown(&in.InfluxdbAdminPassword, p.InfluxdbAdminPassword)
	flex.SetIfKnown(&in.InfluxdbAdminToken, p.InfluxdbAdminToken)
	flex.SetIfKnown(&in.InfluxdbOrg, p.InfluxdbOrg)
	flex.SetIfKnown(&in.InfluxdbBucket, p.InfluxdbBucket)
	c, err := r.client.CreateDatabase(ctx, "influxdb", in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating InfluxDB database",
			fmt.Sprintf("project %s, server %s: %s", p.ProjectUUID.ValueString(), p.ServerUUID.ValueString(), err))
		return
	}

	p.UUID = types.StringValue(c.UUID)
	dbcommon.NormalizeCommonCreateState(&p.CommonModel)
	flex.NormalizeUnknownString(&p.InfluxdbAdminUser)
	flex.NormalizeUnknownString(&p.InfluxdbAdminPassword)
	flex.NormalizeUnknownString(&p.InfluxdbAdminToken)
	flex.NormalizeUnknownString(&p.InfluxdbOrg)
	flex.NormalizeUnknownString(&p.InfluxdbBucket)
	resp.Diagnostics.Append(resp.State.Set(ctx, &p)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ext := p.ExtFields()
	if dbcommon.HasExtendedFields(ext) {
		update := client.UpdateDatabaseInput{}
		dbcommon.SetUpdateExtended(&update, ext)
		if _, err := r.client.UpdateDatabase(ctx, c.UUID, update); err != nil {
			dbcommon.RecoverCreateAfterExtendedError(ctx, r.client, c.UUID, "InfluxDB database", err, resp, func(db *client.Database) {
				flattenDatabase(db, &p)
				resp.Diagnostics.Append(resp.State.Set(ctx, &p)...)
			})
			return
		}
	}

	db, err := r.client.GetDatabase(ctx, c.UUID)
	if err != nil {
		dbcommon.AddCreateReadBackError(resp, "InfluxDB database", c.UUID, err)
		return
	}
	flattenDatabase(db, &p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &p)...)
	tflog.Debug(ctx, "created resource", map[string]interface{}{"resource_type": "coolify_database_influxdb", "uuid": c.UUID})
}
func (r *res) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var s model
	resp.Diagnostics.Append(req.State.Get(ctx, &s)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dbcommon.ReadDatabaseState(ctx, r.client, "coolify_database_influxdb", s.UUID.ValueString(), resp, func(db *client.Database) {
		flattenDatabase(db, &s)
		resp.Diagnostics.Append(resp.State.Set(ctx, &s)...)
	})
}
func (r *res) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var p model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &p)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var s model
	resp.Diagnostics.Append(req.State.Get(ctx, &s)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := rejectInfluxBefore48(r.client); err != nil {
		resp.Diagnostics.AddError("Coolify version cannot update InfluxDB", err.Error())
		return
	}
	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_database_influxdb", "uuid": s.UUID.ValueString()})

	u := client.UpdateDatabaseInput{
		Name:                  flex.StringIfChanged(p.Name, s.Name),
		Description:           flex.StringIfChanged(p.Description, s.Description),
		Image:                 flex.StringIfChanged(p.Image, s.Image),
		IsPublic:              flex.BoolIfChanged(p.IsPublic, s.IsPublic),
		PublicPort:            flex.Int64IfChanged(p.PublicPort, s.PublicPort),
		InfluxdbAdminUser:     flex.StringIfChanged(p.InfluxdbAdminUser, s.InfluxdbAdminUser),
		InfluxdbAdminPassword: flex.StringIfChanged(p.InfluxdbAdminPassword, s.InfluxdbAdminPassword),
		InfluxdbAdminToken:    flex.StringIfChanged(p.InfluxdbAdminToken, s.InfluxdbAdminToken),
		InfluxdbOrg:           flex.StringIfChanged(p.InfluxdbOrg, s.InfluxdbOrg),
		InfluxdbBucket:        flex.StringIfChanged(p.InfluxdbBucket, s.InfluxdbBucket),
	}
	dbcommon.SetUpdateExtendedDiff(&u, p.ExtFields(), s.ExtFields())
	db, err := dbcommon.UpdateDatabase(ctx, r.client, s.UUID.ValueString(), u)
	if err != nil {
		resp.Diagnostics.AddError("Error updating InfluxDB database", fmt.Sprintf("InfluxDB database %s: %s", s.UUID.ValueString(), err))
		return
	}
	flattenDatabase(db, &p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &p)...)
}
func (r *res) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var s model
	resp.Diagnostics.Append(req.State.Get(ctx, &s)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dbcommon.DeleteDatabaseState(ctx, r.client, "coolify_database_influxdb", s.UUID.ValueString(), s.DeleteBackups.ValueBool(), s.Timeouts, resp)
}
func (r *res) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	dbcommon.ImportDatabaseState(ctx, r.client, req, resp)
}
func flattenDatabase(db *client.Database, m *model) {
	dbcommon.FlattenDatabaseCommon(db, m.CommonPtrs())
	dbcommon.FlattenDatabaseExtended(db, m.ExtFields())
	m.InfluxdbAdminUser = flex.StringToFramework(db.InfluxdbAdminUser)
	keepSecret(&m.InfluxdbAdminPassword, db.InfluxdbAdminPassword)
	keepSecret(&m.InfluxdbAdminToken, db.InfluxdbAdminToken)
	m.InfluxdbOrg = flex.StringToFramework(db.InfluxdbOrg)
	m.InfluxdbBucket = flex.StringToFramework(db.InfluxdbBucket)
}

func keepSecret(dst *types.String, apiValue string) {
	if apiValue != "" {
		*dst = types.StringValue(apiValue)
		return
	}
	if dst.IsUnknown() {
		*dst = types.StringNull()
	}
}

func rejectInfluxBefore48(c *client.Client) error {
	if c != nil && c.SupportsCoolify48() {
		return nil
	}
	ver := "unknown"
	if c != nil && c.CoolifyVersion != "" {
		ver = c.CoolifyVersion
	}
	return fmt.Errorf("this Coolify instance (%s) does not accept InfluxDB (added in Coolify v4.8.0)", ver)
}

package serverproxy

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*serverProxyResource)(nil)
	_ resource.ResourceWithConfigure   = (*serverProxyResource)(nil)
	_ resource.ResourceWithImportState = (*serverProxyResource)(nil)
)

type serverProxyResource struct{ client *client.Client }

type serverProxyModel struct {
	ServerUUID                 types.String `tfsdk:"server_uuid"`
	RedirectEnabled            types.Bool   `tfsdk:"redirect_enabled"`
	RedirectURL                types.String `tfsdk:"redirect_url"`
	GenerateExactLabels        types.Bool   `tfsdk:"generate_exact_labels"`
	ProxyType                  types.String `tfsdk:"proxy_type"`
	Configuration              types.String `tfsdk:"configuration"`
	TraefikCertificateResolver types.String `tfsdk:"traefik_certificate_resolver"`
	ProxyErrorPage             types.String `tfsdk:"proxy_error_page"`
	UnknownHostStatus          types.Int64  `tfsdk:"unknown_host_status"`
}

func NewResource() resource.Resource { return &serverProxyResource{} }

func (r *serverProxyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_proxy"
}

func (r *serverProxyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Coolify proxy settings and optional raw configuration for a server. Requires Coolify >= v4.3.0. Destroy leaves the remote proxy configuration in place. An omitted setting keeps the last applied value and does not show as known after apply.",
		Attributes: map[string]schema.Attribute{
			"server_uuid": schema.StringAttribute{Required: true, MarkdownDescription: "Server UUID.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{validate.UUID()}},
			"redirect_enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether HTTP to HTTPS redirect is enabled. Coolify defaults this to `true`. " +
					"Requires Coolify >= v4.3.0. JSON `false` is stored: Laravel 12 `$request->has` sees the key. " +
					"An omitted value keeps the last applied value.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"redirect_url": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "HTTPS redirect target URL. Coolify persists this field (`$request->exists('redirect_url')`). Use a resolvable host; reserved names such as `example.invalid` return 422. An omitted value keeps the last applied value.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"generate_exact_labels": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether to generate exact Docker labels (removes extra labels from containers). " +
					"Requires Coolify >= v4.3.0. JSON `false` is stored: Laravel 12 `$request->has` sees the key. " +
					"An omitted value keeps the last applied value.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"proxy_type": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Proxy type (for example traefik or caddy). An omitted value keeps the last applied value.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"configuration": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Raw proxy Docker Compose written with PUT .../proxy/configuration. " +
					"The provider sends the planned value. Coolify GET/PATCH may also return the previously stored compose when the token can read sensitive data; that response is not used as the PUT body.",
			},
			"proxy_error_page": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Custom HTML shown for unknown hosts when redirect_url is empty, and for resources in maintenance. " +
					"Null or an empty string restores Coolify's default page. At most 1 MiB. " +
					"Requires Coolify >= v4.5.1. On older instances the provider keeps the value in state and does not send it.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{stringvalidator.LengthAtMost(1048576)},
			},
			"unknown_host_status": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "HTTP status for a host that no resource on this server uses. `404` or `503`. " +
					"Traefik and Caddy use it only when redirect is enabled and redirect_url is empty. " +
					"Coolify reads a missing stored value as 503. Requires Coolify >= v4.8.0. " +
					"Setting this on an older instance fails the apply. No Terraform default.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:    []validator.Int64{int64validator.OneOf(404, 503)},
			},
			"traefik_certificate_resolver": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Traefik certificate resolver for generated HTTPS routers on this server. " +
					"Null lets the proxy use its own certificates. \"none\" turns the resolver off. " +
					"Letters, digits, underscore, and hyphen only, at most 255 characters. " +
					"Coolify tag v4.4.6 does not accept this key (it landed on main after that tag, and that main still reports version 4.4.6). " +
					"Leave it unset on v4.4.6 and older. Setting it on those servers returns 422.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators: []validator.String{
					stringvalidator.LengthAtMost(255),
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^[A-Za-z0-9_-]+$`),
						"must contain only letters, digits, underscores, and hyphens",
					),
				},
			},
		},
	}
}

func (r *serverProxyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func proxyUpdateFromPlan(plan serverProxyModel) client.ServerProxyUpdateInput {
	in := client.ServerProxyUpdateInput{}
	if !plan.RedirectEnabled.IsNull() && !plan.RedirectEnabled.IsUnknown() {
		v := plan.RedirectEnabled.ValueBool()
		in.RedirectEnabled = &v
	}
	if !plan.RedirectURL.IsNull() && !plan.RedirectURL.IsUnknown() {
		v := plan.RedirectURL.ValueString()
		in.RedirectURL = &v
	}
	if !plan.GenerateExactLabels.IsNull() && !plan.GenerateExactLabels.IsUnknown() {
		v := plan.GenerateExactLabels.ValueBool()
		in.GenerateExactLabels = &v
	}
	if !plan.ProxyType.IsNull() && !plan.ProxyType.IsUnknown() {
		v := plan.ProxyType.ValueString()
		in.ProxyType = &v
	}
	if !plan.TraefikCertificateResolver.IsNull() && !plan.TraefikCertificateResolver.IsUnknown() {
		v := plan.TraefikCertificateResolver.ValueString()
		in.TraefikCertificateResolver = &v
	}
	if !plan.ProxyErrorPage.IsNull() && !plan.ProxyErrorPage.IsUnknown() {
		v := plan.ProxyErrorPage.ValueString()
		in.ProxyErrorPage = &v
	}
	if !plan.UnknownHostStatus.IsNull() && !plan.UnknownHostStatus.IsUnknown() {
		v := plan.UnknownHostStatus.ValueInt64()
		in.UnknownHostStatus = &v
	}
	return in
}

func flattenProxy(got *client.ServerProxy, plan *serverProxyModel) {
	if got.RedirectEnabled != nil {
		plan.RedirectEnabled = types.BoolValue(*got.RedirectEnabled)
	} else if plan.RedirectEnabled.IsUnknown() {
		plan.RedirectEnabled = types.BoolNull()
	}
	if got.RedirectURL != "" {
		plan.RedirectURL = types.StringValue(got.RedirectURL)
	} else if plan.RedirectURL.IsUnknown() {
		plan.RedirectURL = types.StringNull()
	}
	if got.GenerateExactLabels != nil {
		plan.GenerateExactLabels = types.BoolValue(*got.GenerateExactLabels)
	} else if plan.GenerateExactLabels.IsUnknown() {
		plan.GenerateExactLabels = types.BoolNull()
	}
	if got.ProxyType != "" {
		plan.ProxyType = types.StringValue(strings.ToLower(got.ProxyType))
	}
	if got.TraefikCertificateResolver != nil && *got.TraefikCertificateResolver != "" {
		plan.TraefikCertificateResolver = types.StringValue(*got.TraefikCertificateResolver)
	} else if plan.TraefikCertificateResolver.IsUnknown() {
		plan.TraefikCertificateResolver = types.StringNull()
	}
	if got.ProxyErrorPage != nil && *got.ProxyErrorPage != "" {
		plan.ProxyErrorPage = types.StringValue(*got.ProxyErrorPage)
	} else if plan.ProxyErrorPage.IsUnknown() {
		plan.ProxyErrorPage = types.StringNull()
	}
	if got.UnknownHostStatus != nil {
		plan.UnknownHostStatus = types.Int64Value(*got.UnknownHostStatus)
	} else if plan.UnknownHostStatus.IsUnknown() {
		plan.UnknownHostStatus = types.Int64Null()
	}
	if got.Configuration != "" && !plan.Configuration.IsNull() && !plan.Configuration.IsUnknown() {
		plan.Configuration = types.StringValue(got.Configuration)
	}
}

func (r *serverProxyResource) apply(ctx context.Context, plan *serverProxyModel) error {
	uuid := plan.ServerUUID.ValueString()
	input := proxyUpdateFromPlan(*plan)
	// GET and PATCH include last_saved_proxy_configuration when the token
	// can read sensitive data. flattenProxy would copy that into the plan
	// and PUT would write the previous compose back (#842).
	plannedConfig := plan.Configuration

	current, err := r.client.GetServerProxy(ctx, uuid)
	if err != nil && !client.IsNotFound(err) {
		return err
	}
	if current != nil {
		flattenProxy(current, plan)
		plan.Configuration = plannedConfig
	}

	wantType := ""
	if input.ProxyType != nil {
		wantType = strings.ToLower(*input.ProxyType)
	}
	curType := ""
	if current != nil {
		curType = strings.ToLower(current.ProxyType)
	}
	// changeProxy() is async and resets redirect_url. Skip a type PATCH
	// when the value is already current so a later redirect_url write
	// is not wiped by a no-op type change.
	typeChanged := input.ProxyType != nil && wantType != curType
	input.ProxyType = nil

	if typeChanged {
		typeVal := wantType
		got, err := r.client.UpdateServerProxy(ctx, uuid, client.ServerProxyUpdateInput{ProxyType: &typeVal})
		if err != nil {
			return err
		}
		flattenProxy(got, plan)
	}
	input = r.withoutUnsupportedProxyErrorPage(input)
	if input.RedirectEnabled != nil || input.RedirectURL != nil || input.GenerateExactLabels != nil || input.TraefikCertificateResolver != nil || input.ProxyErrorPage != nil || input.UnknownHostStatus != nil {
		got, err := r.client.UpdateServerProxy(ctx, uuid, input)
		if err != nil {
			return err
		}
		flattenProxy(got, plan)
	}
	if typeChanged && input.RedirectURL != nil && *input.RedirectURL != "" {
		if err := r.ensureRedirectURL(ctx, uuid, *input.RedirectURL, plan); err != nil {
			return err
		}
	}
	plan.Configuration = plannedConfig
	if !plannedConfig.IsNull() && !plannedConfig.IsUnknown() && plannedConfig.ValueString() != "" {
		return r.client.PutServerProxyConfiguration(ctx, uuid, plannedConfig.ValueString())
	}
	return nil
}

// ensureRedirectURL re-applies redirect_url if an async changeProxy()
// refresh dropped it after a proxy_type PATCH.
func (r *serverProxyResource) ensureRedirectURL(ctx context.Context, uuid, want string, plan *serverProxyModel) error {
	deadline := time.Now().Add(8 * time.Second)
	for {
		got, err := r.client.GetServerProxy(ctx, uuid)
		if err != nil {
			return err
		}
		if got.RedirectURL == want {
			flattenProxy(got, plan)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("redirect_url %q did not persist after proxy_type change (GET has %q)", want, got.RedirectURL)
		}
		url := want
		got, err = r.client.UpdateServerProxy(ctx, uuid, client.ServerProxyUpdateInput{RedirectURL: &url})
		if err != nil {
			return err
		}
		flattenProxy(got, plan)
		if got.RedirectURL == want {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (r *serverProxyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serverProxyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnProxyErrorPage(r.client, plan.ProxyErrorPage, &resp.Diagnostics)
	if rejectUnknownHostStatus(r.client, plan.UnknownHostStatus, &resp.Diagnostics) {
		return
	}
	if err := r.apply(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Error applying server proxy", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *serverProxyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serverProxyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, err := r.client.GetServerProxy(ctx, state.ServerUUID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading server proxy", fmt.Sprintf("%s: %s", state.ServerUUID.ValueString(), err))
		return
	}
	flattenProxy(got, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *serverProxyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan serverProxyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	warnProxyErrorPage(r.client, plan.ProxyErrorPage, &resp.Diagnostics)
	if rejectUnknownHostStatus(r.client, plan.UnknownHostStatus, &resp.Diagnostics) {
		return
	}
	if err := r.apply(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Error updating server proxy", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *serverProxyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// No DELETE API; leave remote config in place.
}

func (r *serverProxyResource) withoutUnsupportedProxyErrorPage(input client.ServerProxyUpdateInput) client.ServerProxyUpdateInput {
	if r.client != nil && !r.client.SupportsCoolify451() {
		input.ProxyErrorPage = nil
	}
	return input
}

func rejectUnknownHostStatus(c *client.Client, v types.Int64, diags *diag.Diagnostics) bool {
	if diags == nil || v.IsNull() || v.IsUnknown() || (c != nil && c.SupportsCoolify48()) {
		return false
	}
	ver := "unknown"
	if c != nil && c.CoolifyVersion != "" {
		ver = c.CoolifyVersion
	}
	diags.AddError(
		"Coolify version cannot set unknown_host_status",
		fmt.Sprintf("This Coolify instance (%s) does not accept unknown_host_status (added in Coolify v4.8.0). Remove unknown_host_status, or upgrade Coolify.", ver),
	)
	return true
}

func warnProxyErrorPage(c *client.Client, v types.String, diags *diag.Diagnostics) {
	if diags == nil || c == nil || c.SupportsCoolify451() || v.IsNull() || v.IsUnknown() {
		return
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	diags.AddWarning(
		"Coolify version cannot write proxy_error_page",
		fmt.Sprintf("This Coolify instance (%s) is older than v4.5.1. proxy_error_page stays in state and is not sent.", ver),
	)
}

func (r *serverProxyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if err := validate.ImportUUID(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("server_uuid"), req, resp)
}

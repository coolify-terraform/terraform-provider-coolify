package notificationntfy

import (
	"context"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = (*ntfyResource)(nil)
	_ resource.ResourceWithConfigure   = (*ntfyResource)(nil)
	_ resource.ResourceWithImportState = (*ntfyResource)(nil)
)

type ntfyResource struct {
	client *client.Client
}

type model struct {
	ID         types.String `tfsdk:"id"`
	Enabled    types.Bool   `tfsdk:"enabled"`
	URL        types.String `tfsdk:"url"`
	Topic      types.String `tfsdk:"topic"`
	AuthMethod types.String `tfsdk:"auth_method"`
	Token      types.String `tfsdk:"token"`
	Username   types.String `tfsdk:"username"`
	Password   types.String `tfsdk:"password"`

	PrioritySuccess types.Int64 `tfsdk:"priority_success"`
	PriorityInfo    types.Int64 `tfsdk:"priority_info"`
	PriorityWarning types.Int64 `tfsdk:"priority_warning"`
	PriorityError   types.Int64 `tfsdk:"priority_error"`

	ServerAutoUpdate types.Bool `tfsdk:"server_auto_update"`

	notificationcommon.EventModel
}

// NewResource returns a new Ntfy notification resource.
func NewResource() resource.Resource {
	return &ntfyResource{}
}

func (r *ntfyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_notification_ntfy"
}

func (r *ntfyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the current team's Ntfy notification settings in Coolify. " +
			"This is a team-scoped singleton (one configuration per team, selected by the API token). " +
			"Requires Coolify >= v4.8.0.\n\n" +
			"On destroy, Ntfy notifications are disabled (`enabled = false`); the server, topic, and credentials are left unchanged. " +
			"Import with id `current`.",
		Attributes: notificationcommon.MergeAttrs(channelAttrs(), notificationcommon.EventSchemaAttrs("Ntfy")),
	}
}

func channelAttrs() map[string]schema.Attribute {
	secret := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: desc + " Sensitive; Coolify may omit it on read unless the API token " +
				"can read sensitive fields (`read:sensitive` or root). Preserve the value in configuration after import.",
			Optional:  true,
			Computed:  true,
			Sensitive: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		}
	}
	priority := func(desc string, def int64) schema.Int64Attribute {
		return schema.Int64Attribute{
			MarkdownDescription: desc + " ntfy priorities are 1 (min) through 5 (max). Requires Coolify >= v4.8.0.",
			Optional:            true,
			Computed:            true,
			Default:             int64default.StaticInt64(def),
			Validators:          []validator.Int64{int64validator.Between(1, 5)},
		}
	}
	return map[string]schema.Attribute{
		"id":      notificationcommon.IDAttribute(),
		"enabled": notificationcommon.EnabledAttribute("Ntfy"),
		"url":     secret("Ntfy server URL."),
		"topic":   secret("Ntfy topic. Letters, numbers, underscores, and hyphens, at most 64 characters."),
		"auth_method": schema.StringAttribute{
			MarkdownDescription: "How Coolify authenticates to the Ntfy server. One of `none`, `token`, or `basic`. Requires Coolify >= v4.8.0.",
			Optional:            true,
			Computed:            true,
			Validators:          []validator.String{stringvalidator.OneOf("none", "token", "basic")},
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		},
		"token":            secret("Ntfy token. Used when auth_method is `token`."),
		"username":         secret("Ntfy username. Used when auth_method is `basic`."),
		"password":         secret("Ntfy password. Used when auth_method is `basic`."),
		"priority_success": priority("Priority for success notifications. Coolify uses 2 when the column is null.", 2),
		"priority_info":    priority("Priority for info notifications.", 3),
		"priority_warning": priority("Priority for warning notifications.", 4),
		"priority_error":   priority("Priority for error notifications.", 5),
		"server_auto_update": schema.BoolAttribute{
			MarkdownDescription: "Notify when a server auto-update finishes. Requires Coolify >= v4.8.0.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		},
	}
}

func (r *ntfyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *ntfyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_notification_ntfy"})
	input, err := createInputFromPlan(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	updated, err := r.client.UpdateNtfyNotifications(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error configuring Ntfy notifications", err.Error())
		return
	}
	if err := flatten(r.client, updated, &plan); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ntfyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_notification_ntfy"})
	got, err := r.client.GetNtfyNotifications(ctx)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Ntfy notifications", err.Error())
		return
	}
	if err := flatten(r.client, got, &state); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ntfyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_notification_ntfy"})
	input, err := updateInputFromPlan(plan, state)
	if err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	updated, err := r.client.UpdateNtfyNotifications(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Ntfy notifications", err.Error())
		return
	}
	if err := flatten(r.client, updated, &plan); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ntfyResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "deleting resource (disabling Ntfy notifications)", map[string]interface{}{"resource_type": "coolify_notification_ntfy"})
	enabled := false
	_, err := r.client.UpdateNtfyNotifications(ctx, client.UpdateNtfyNotificationInput{Enabled: &enabled})
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error disabling Ntfy notifications on destroy", err.Error())
	}
}

func (r *ntfyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	notificationcommon.ImportStateCurrent(ctx, req, resp, "coolify_notification_ntfy")
}

func createInputFromPlan(plan model) (client.UpdateNtfyNotificationInput, error) {
	in := client.UpdateNtfyNotificationInput{
		Enabled:          flex.BoolValueOrNull(plan.Enabled),
		ServerAutoUpdate: flex.BoolValueOrNull(plan.ServerAutoUpdate),
	}
	if err := client.ApplyEventUpdate(&in, plan.CreateUpdate()); err != nil {
		return in, err
	}
	setString(&in.URL, plan.URL)
	setString(&in.Topic, plan.Topic)
	setString(&in.AuthMethod, plan.AuthMethod)
	setString(&in.Token, plan.Token)
	setString(&in.Username, plan.Username)
	setString(&in.Password, plan.Password)
	in.PrioritySuccess = ntfyPriority(plan.PrioritySuccess)
	in.PriorityInfo = ntfyPriority(plan.PriorityInfo)
	in.PriorityWarning = ntfyPriority(plan.PriorityWarning)
	in.PriorityError = ntfyPriority(plan.PriorityError)
	return in, nil
}

func updateInputFromPlan(plan, state model) (client.UpdateNtfyNotificationInput, error) {
	in := client.UpdateNtfyNotificationInput{
		Enabled:          flex.BoolIfChanged(plan.Enabled, state.Enabled),
		ServerAutoUpdate: flex.BoolIfChanged(plan.ServerAutoUpdate, state.ServerAutoUpdate),
	}
	if err := client.ApplyEventUpdate(&in, plan.DiffUpdate(state.EventModel)); err != nil {
		return in, err
	}
	in.URL = flex.StringIfChanged(plan.URL, state.URL)
	in.Topic = flex.StringIfChanged(plan.Topic, state.Topic)
	in.AuthMethod = flex.StringIfChanged(plan.AuthMethod, state.AuthMethod)
	in.Token = flex.StringIfChanged(plan.Token, state.Token)
	in.Username = flex.StringIfChanged(plan.Username, state.Username)
	in.Password = flex.StringIfChanged(plan.Password, state.Password)
	in.PrioritySuccess = ntfyPriorityChanged(plan.PrioritySuccess, state.PrioritySuccess)
	in.PriorityInfo = ntfyPriorityChanged(plan.PriorityInfo, state.PriorityInfo)
	in.PriorityWarning = ntfyPriorityChanged(plan.PriorityWarning, state.PriorityWarning)
	in.PriorityError = ntfyPriorityChanged(plan.PriorityError, state.PriorityError)
	return in, nil
}

func flatten(c *client.Client, api *client.NtfyNotificationSettings, m *model) error {
	priorImage := m.ImageVulnerabilities
	ev, err := client.EventsFrom(api)
	if err != nil {
		return err
	}
	m.FlattenEvents(ev)
	if c == nil || !c.SupportsCoolify47() {
		m.RestoreImageVulnerabilities(priorImage)
	}
	m.ID = types.StringValue(notificationcommon.ImportIDCurrent)
	m.Enabled = types.BoolValue(api.Enabled)
	m.ServerAutoUpdate = types.BoolValue(api.ServerAutoUpdate)
	flex.SetStringPreserveEmpty(&m.URL, api.URL)
	flex.SetStringPreserveEmpty(&m.Topic, api.Topic)
	flex.SetStringPreserveEmpty(&m.AuthMethod, api.AuthMethod)
	flex.SetStringPreserveEmpty(&m.Token, api.Token)
	flex.SetStringPreserveEmpty(&m.Username, api.Username)
	flex.SetStringPreserveEmpty(&m.Password, api.Password)
	m.PrioritySuccess = types.Int64Value(int64(api.PrioritySuccess))
	m.PriorityInfo = types.Int64Value(int64(api.PriorityInfo))
	m.PriorityWarning = types.Int64Value(int64(api.PriorityWarning))
	m.PriorityError = types.Int64Value(int64(api.PriorityError))
	return nil
}

func setString(dst **string, v types.String) {
	if flex.StringValueConfigured(v) {
		s := v.ValueString()
		*dst = &s
	}
}

func ntfyPriority(v types.Int64) *int {
	p := flex.Int64PtrFromFramework(v)
	if p == nil {
		return nil
	}
	n := int(*p)
	return &n
}

func ntfyPriorityChanged(plan, state types.Int64) *int {
	p := flex.Int64IfChanged(plan, state)
	if p == nil {
		return nil
	}
	n := int(*p)
	return &n
}

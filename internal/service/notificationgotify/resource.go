package notificationgotify

import (
	"context"
	"regexp"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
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
	_ resource.Resource                = (*gotifyResource)(nil)
	_ resource.ResourceWithConfigure   = (*gotifyResource)(nil)
	_ resource.ResourceWithImportState = (*gotifyResource)(nil)
)

// gotifyTokenPattern rejects ASCII control characters. Coolify's rule is
// not_regex:/[\x00-\x1F\x7F]/ with max 255. An empty token is allowed.
var gotifyTokenPattern = regexp.MustCompile(`^[^\x00-\x1F\x7F]*$`)

type gotifyResource struct {
	client *client.Client
}

type gotifyModel struct {
	ID      types.String `tfsdk:"id"`
	Enabled types.Bool   `tfsdk:"enabled"`
	URL     types.String `tfsdk:"url"`
	Token   types.String `tfsdk:"token"`

	notificationcommon.EventModel
}

// NewResource returns the team Gotify notification resource.
func NewResource() resource.Resource {
	return &gotifyResource{}
}

func (r *gotifyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_notification_gotify"
}

func (r *gotifyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the current team's Gotify notification settings in Coolify. " +
			"This is a team-scoped singleton (one configuration per team, selected by the API token). " +
			"The routes exist on Coolify next. Stable 4.7.11 returns 404. " +
			"A preview image can report `4.8.0-rc.1` before those routes are in the image, and that image also returns 404. " +
			"The provider rejects the read and the write when the reported version is below `4.8.0`.\n\n" +
			"On destroy, Gotify notifications are disabled (`enabled = false`). The URL and token stay. " +
			"Changing `url` while `token` is known sends the token again, because Coolify clears the stored token when the URL changes and the token key is missing. " +
			"Omitting `url`, or setting it null, keeps the stored URL. " +
			"Import with id `current`.",
		Attributes: notificationcommon.MergeAttrs(channelAttrs(), notificationcommon.EventSchemaAttrs("Gotify")),
	}
}

func channelAttrs() map[string]schema.Attribute {
	secret := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: desc + " Sensitive. Coolify may omit it on read unless the API token " +
				"can read sensitive fields (`read:sensitive` or root). Preserve the value in configuration after import.",
			Optional:  true,
			Computed:  true,
			Sensitive: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		}
	}
	token := secret("Gotify application token.")
	token.Validators = []validator.String{
		stringvalidator.UTF8LengthAtMost(255),
		stringvalidator.RegexMatches(gotifyTokenPattern, "must not contain a control character"),
	}
	return map[string]schema.Attribute{
		"id":      notificationcommon.IDAttribute(),
		"enabled": notificationcommon.EnabledAttribute("Gotify"),
		"url":     secret("Gotify server URL (http or https). Coolify rejects link-local and metadata addresses."),
		"token":   token,
	}
}

func (r *gotifyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = flex.ConfigureClient(req, &resp.Diagnostics)
}

func (r *gotifyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan gotifyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "creating resource", map[string]interface{}{"resource_type": "coolify_notification_gotify"})
	input, err := createInputFromPlan(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	updated, err := r.client.UpdateGotifyNotifications(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error configuring Gotify notifications", err.Error())
		return
	}
	if err := flatten(r.client, updated, &plan); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gotifyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gotifyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": "coolify_notification_gotify"})
	got, err := r.client.GetGotifyNotifications(ctx)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Gotify notifications", err.Error())
		return
	}
	if err := flatten(r.client, got, &state); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gotifyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan gotifyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state gotifyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "updating resource", map[string]interface{}{"resource_type": "coolify_notification_gotify"})
	input, err := updateInputFromPlan(plan, state)
	if err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	updated, err := r.client.UpdateGotifyNotifications(ctx, input)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Gotify notifications", err.Error())
		return
	}
	if err := flatten(r.client, updated, &plan); err != nil {
		resp.Diagnostics.AddError("Error mapping notification settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gotifyResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "deleting resource (disabling Gotify notifications)", map[string]interface{}{"resource_type": "coolify_notification_gotify"})
	enabled := false
	_, err := r.client.UpdateGotifyNotifications(ctx, client.UpdateGotifyNotificationInput{Enabled: &enabled})
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error disabling Gotify notifications on destroy", err.Error())
	}
}

func (r *gotifyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	notificationcommon.ImportStateCurrent(ctx, req, resp, "coolify_notification_gotify")
}

func createInputFromPlan(plan gotifyModel) (client.UpdateGotifyNotificationInput, error) {
	in := client.UpdateGotifyNotificationInput{
		Enabled: flex.BoolValueOrNull(plan.Enabled),
	}
	if err := client.ApplyEventUpdate(&in, plan.CreateUpdate()); err != nil {
		return in, err
	}
	setString(&in.URL, plan.URL)
	setString(&in.Token, plan.Token)
	return in, nil
}

func updateInputFromPlan(plan, state gotifyModel) (client.UpdateGotifyNotificationInput, error) {
	in := client.UpdateGotifyNotificationInput{
		Enabled: flex.BoolIfChanged(plan.Enabled, state.Enabled),
	}
	if err := client.ApplyEventUpdate(&in, plan.DiffUpdate(state.EventModel)); err != nil {
		return in, err
	}
	in.URL = flex.StringIfChanged(plan.URL, state.URL)
	if urlStringChanged(plan.URL, state.URL) && !plan.Token.IsNull() && !plan.Token.IsUnknown() {
		token := plan.Token.ValueString()
		in.Token = &token
	} else {
		in.Token = flex.StringIfChanged(plan.Token, state.Token)
	}
	return in, nil
}

func urlStringChanged(plan, state types.String) bool {
	if plan.IsNull() || plan.IsUnknown() || state.IsNull() || state.IsUnknown() {
		return false
	}
	return plan.ValueString() != state.ValueString()
}

func flatten(c *client.Client, api *client.GotifyNotificationSettings, m *gotifyModel) error {
	priorImage := m.ImageVulnerabilities
	priorAuto := m.ServerAutoUpdate
	ev, err := client.EventsFrom(api)
	if err != nil {
		return err
	}
	m.FlattenEvents(ev)
	if c == nil || !c.SupportsCoolify47() {
		m.RestoreImageVulnerabilities(priorImage)
	}
	if c == nil || !c.SupportsCoolify48() {
		m.RestoreServerAutoUpdate(priorAuto)
	}
	m.ID = types.StringValue(notificationcommon.ImportIDCurrent)
	m.Enabled = types.BoolValue(api.Enabled)
	flex.SetStringPreserveEmpty(&m.URL, api.URL)
	flex.SetStringPreserveEmpty(&m.Token, api.Token)
	return nil
}

func setString(dst **string, v types.String) {
	if flex.StringValueConfigured(v) {
		s := v.ValueString()
		*dst = &s
	}
}

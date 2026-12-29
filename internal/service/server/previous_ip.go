package server

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// isCoolifyPlaceholderIP matches Server::isPlaceholderIp. The restore route
// succeeds only while the stored address is one of these.
func isCoolifyPlaceholderIP(ip string) bool {
	switch strings.TrimSpace(ip) {
	case "", "1.2.3.4", "0.0.0.0", "::":
		return true
	default:
		return false
	}
}

func restorePreviousIPEnabled(v types.Bool) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueBool()
}

// restorePreviousIPChanging is true only for the apply that turns the
// one-shot on. A later apply that leaves it true must not call again:
// Coolify answers 422 once the address is no longer a placeholder.
func restorePreviousIPChanging(plan, state types.Bool) bool {
	if !restorePreviousIPEnabled(plan) || state.IsUnknown() {
		return false
	}
	return !restorePreviousIPEnabled(state)
}

// resolveRestorePreviousIP stores false when Coolify did not return the
// trigger. The API has no such field.
func resolveRestorePreviousIP(v *types.Bool) {
	if v == nil {
		return
	}
	if v.IsNull() || v.IsUnknown() {
		*v = types.BoolValue(false)
	}
}

func restorePreviousIPVersionError(c *client.Client) error {
	if c == nil {
		return fmt.Errorf("provider client is not configured")
	}
	if c.SupportsRestorePreviousIP() {
		return nil
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	return fmt.Errorf("this Coolify instance (%s) does not have POST /servers/{uuid}/previous-ip/restore (added in Coolify v4.7.14). Tag v4.7.13 does not have this route", ver)
}

func rejectRestorePreviousIPOnCreate(c *client.Client, v types.Bool) error {
	if !restorePreviousIPEnabled(v) {
		return nil
	}
	if err := restorePreviousIPVersionError(c); err != nil {
		return err
	}
	return fmt.Errorf("restore_previous_ip runs on a server that already exists. Omit it on create, or set it to false, and set it to true on a later apply")
}

func restorePreviousIPPlanBlock(c *client.Client, plan, state *serverResourceModel) (string, string, bool) {
	if plan.RestorePreviousIP.IsUnknown() || !restorePreviousIPEnabled(plan.RestorePreviousIP) {
		return "", "", false
	}
	if err := restorePreviousIPVersionError(c); err != nil {
		return "Coolify version cannot restore the previous IP", err.Error(), true
	}
	if state != nil {
		return "", "", false
	}
	return "Cannot restore the previous IP during create",
		"restore_previous_ip runs on a server that already exists. Omit it on create, or set it to false, and set it to true on a later apply.",
		true
}

func planRestorePreviousIP(c *client.Client, plan, cfg *serverResourceModel, state *serverResourceModel, diags *diag.Diagnostics) {
	if plan == nil {
		return
	}
	if summary, detail, stop := restorePreviousIPPlanBlock(c, plan, state); stop {
		if diags != nil {
			diags.AddError(summary, detail)
		}
		return
	}
	if state == nil {
		return
	}
	// The bool only decides whether to POST. A placeholder in config must
	// not replace the address already stored, including after the flag is
	// set back to false.
	configIP := plan.IP
	if cfg != nil {
		configIP = cfg.IP
	}
	kept := keepRestoredServerIP(plan.IP, state.IP, configIP)
	if kept.Equal(plan.IP) {
		return
	}
	// ip differing from config marks every null computed attribute unknown
	// before ModifyPlan. Put those prior values back so the kept address
	// is not an update of the whole server. Unknown config references stay
	// unknown.
	plan.IP = kept
	if cfg != nil {
		copyNullConfigFromState(plan, state, cfg)
	}
	plan.IP = kept
}

// copyNullConfigFromState fills unknown plan attributes from state only when
// configuration is null. An unknown config value is a reference and must
// stay unknown. A known plan value is a user change and is left alone.
func copyNullConfigFromState(plan, state, cfg *serverResourceModel) {
	if plan == nil || state == nil || cfg == nil {
		return
	}
	pv := reflect.ValueOf(plan).Elem()
	sv := reflect.ValueOf(state).Elem()
	cv := reflect.ValueOf(cfg).Elem()
	for i := 0; i < pv.NumField(); i++ {
		pf := pv.Field(i)
		if !pf.CanSet() {
			continue
		}
		if unknown, ok := valueBoolMethod(pf, "IsUnknown"); !ok || !unknown {
			continue
		}
		cf := cv.Field(i)
		isNull, nullOK := valueBoolMethod(cf, "IsNull")
		if !nullOK || !isNull {
			continue
		}
		sf := sv.Field(i)
		if unknown, ok := valueBoolMethod(sf, "IsUnknown"); ok && unknown {
			continue
		}
		pf.Set(sf)
	}
}

func valueBoolMethod(v reflect.Value, name string) (bool, bool) {
	method := v.MethodByName(name)
	if !method.IsValid() {
		return false, false
	}
	out := method.Call(nil)
	if len(out) != 1 || out[0].Kind() != reflect.Bool {
		return false, false
	}
	return out[0].Bool(), true
}

// keepPlannedPlaceholderIP puts the planned placeholder back after flatten.
// The PATCH omitted it, so Coolify still has the other address. A known
// plan cannot switch to that address. The next read stores it. This also
// covers an ip that was unknown during planning and is a placeholder by apply.
func keepPlannedPlaceholderIP(planned types.String, model *serverResourceModel) {
	if model == nil || planned.IsNull() || planned.IsUnknown() {
		return
	}
	if !isCoolifyPlaceholderIP(planned.ValueString()) {
		return
	}
	model.IP = planned
}

// reconcileRestoredServerIP keeps this apply's state on the planned ip.
// Coolify's response does not include the restored address, and a known
// plan cannot switch to a different one. A placeholder plan stays until
// the next read. Any other plan is written after the restore so the
// server matches the configuration.
func reconcileRestoredServerIP(ctx context.Context, c *client.Client, uuid string, planned types.String, model *serverResourceModel) error {
	if c == nil || model == nil || planned.IsNull() || planned.IsUnknown() {
		return nil
	}
	got := ""
	if !model.IP.IsNull() && !model.IP.IsUnknown() {
		got = model.IP.ValueString()
	}
	if NormalizeServerIP(planned.ValueString()) == NormalizeServerIP(got) {
		model.IP = planned
		return nil
	}
	if isCoolifyPlaceholderIP(planned.ValueString()) {
		model.IP = planned
		return nil
	}
	ip := planned.ValueString()
	if _, err := c.UpdateServer(ctx, uuid, client.UpdateServerInput{IP: &ip}); err != nil {
		return err
	}
	model.IP = planned
	return nil
}

// keepRestoredServerIP stops the next plan from writing the placeholder
// back over the address the restore just stored.
func keepRestoredServerIP(planIP, stateIP, configIP types.String) types.String {
	if configIP.IsNull() || configIP.IsUnknown() || stateIP.IsNull() || stateIP.IsUnknown() {
		return planIP
	}
	if !isCoolifyPlaceholderIP(configIP.ValueString()) || isCoolifyPlaceholderIP(stateIP.ValueString()) {
		return planIP
	}
	return stateIP
}

// prepareRestorePreviousIP drops ip from the PATCH that runs in the same
// apply. Sending the placeholder first makes the restore answer 422.
func prepareRestorePreviousIP(c *client.Client, plan, state types.Bool, input *client.UpdateServerInput) (bool, error) {
	if !restorePreviousIPChanging(plan, state) {
		return false, nil
	}
	if err := restorePreviousIPVersionError(c); err != nil {
		return false, err
	}
	if input != nil {
		input.IP = nil
	}
	return true, nil
}

// omitRestoredPlaceholderIP drops a placeholder ip when state already has
// another address. ModifyPlan usually rewrites that plan. An ip that was
// unknown during planning can still arrive here as a placeholder, and
// setting the flag back to false must not undo the restore.
func omitRestoredPlaceholderIP(planIP, stateIP types.String, input *client.UpdateServerInput) {
	if input == nil || planIP.IsNull() || planIP.IsUnknown() || stateIP.IsNull() || stateIP.IsUnknown() {
		return
	}
	if isCoolifyPlaceholderIP(planIP.ValueString()) && !isCoolifyPlaceholderIP(stateIP.ValueString()) {
		input.IP = nil
	}
}

func restoreServerPreviousIP(ctx context.Context, c *client.Client, uuid string) error {
	tflog.Debug(ctx, "restoring previous server IP", map[string]interface{}{
		"resource_type": "coolify_server",
		"uuid":          uuid,
	})
	return c.RestoreServerPreviousIP(ctx, uuid)
}

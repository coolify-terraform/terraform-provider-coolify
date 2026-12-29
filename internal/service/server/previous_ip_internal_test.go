package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIsCoolifyPlaceholderIP(t *testing.T) {
	t.Parallel()
	for _, ip := range []string{"", "  ", "1.2.3.4", "0.0.0.0", "::"} {
		if !isCoolifyPlaceholderIP(ip) {
			t.Errorf("isCoolifyPlaceholderIP(%q) = false, want true", ip)
		}
	}
	if isCoolifyPlaceholderIP("203.0.113.10") {
		t.Fatal("a real address was treated as a placeholder")
	}
}

func TestRestorePreviousIPChanging(t *testing.T) {
	t.Parallel()
	trueVal := types.BoolValue(true)
	falseVal := types.BoolValue(false)
	if !restorePreviousIPChanging(trueVal, falseVal) {
		t.Fatal("false to true should call")
	}
	if !restorePreviousIPChanging(trueVal, types.BoolNull()) {
		t.Fatal("null to true should call")
	}
	if restorePreviousIPChanging(trueVal, trueVal) {
		t.Fatal("true to true must not call again")
	}
	if restorePreviousIPChanging(falseVal, falseVal) || restorePreviousIPChanging(types.BoolUnknown(), falseVal) {
		t.Fatal("false or unknown must not call")
	}
}

func TestCopyNullConfigFromStateLeavesReferences(t *testing.T) {
	t.Parallel()
	plan := &serverResourceModel{
		Name:           types.StringUnknown(),
		PrivateKeyUUID: types.StringUnknown(),
		SSHHostKey:     types.StringUnknown(),
		IsReachable:    types.BoolUnknown(),
	}
	state := &serverResourceModel{
		Name:           types.StringValue("old"),
		PrivateKeyUUID: types.StringValue("pk"),
		SSHHostKey:     types.StringValue("ssh-ed25519 AAAA"),
		IsReachable:    types.BoolValue(true),
	}
	cfg := &serverResourceModel{
		Name:           types.StringUnknown(),
		PrivateKeyUUID: types.StringUnknown(),
		SSHHostKey:     types.StringUnknown(),
		IsReachable:    types.BoolNull(),
	}
	copyNullConfigFromState(plan, state, cfg)
	if !plan.Name.IsUnknown() || !plan.PrivateKeyUUID.IsUnknown() || !plan.SSHHostKey.IsUnknown() {
		t.Fatal("unknown configuration was replaced from state")
	}
	if plan.IsReachable.IsNull() || !plan.IsReachable.ValueBool() {
		t.Fatalf("null config computed = %v, want true from state", plan.IsReachable)
	}
}

func TestUpdate_ResolvedPlaceholderMatchesPlan(t *testing.T) {
	t.Parallel()
	for _, flag := range []bool{true, false} {
		name := "flag stays true"
		if !flag {
			name = "flag turns false"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertResolvedPlaceholderMatchesPlan(t, flag)
		})
	}
}

// assertResolvedPlaceholderMatchesPlan is the apply that follows a plan where
// ip was unknown. ModifyPlan leaves that unknown ip alone. Apply then supplies
// the placeholder. State already holds the restored address and the flag is
// not rising, so the PATCH must omit the placeholder and state must keep the
// planned value. Returning Coolify's address is an inconsistent result.
func assertResolvedPlaceholderMatchesPlan(t *testing.T, planFlag bool) {
	t.Helper()
	var sawIP atomic.Bool
	var sawDescription atomic.Bool
	api := &client.Server{
		UUID: "bbbb0001-0001-4000-8000-000000000001", Name: "my-server", Description: "before",
		IP: "203.0.113.10", Port: 22, User: "root", IsReachable: true, IsUsable: true,
		Settings: &client.ServerSettings{
			ConcurrentBuilds: 2, DynamicTimeout: 3600, DeploymentQueueLimit: 25,
			ConnectionTimeout: 10, ServerDiskUsageNotificationThreshold: 80,
			ServerDiskUsageCheckFrequency: "*/5 * * * *", IsTerminalEnabled: true,
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPatch:
			raw, _ := io.ReadAll(r.Body)
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Errorf("decode patch: %v", err)
			}
			if _, ok := fields["ip"]; ok {
				sawIP.Store(true)
			}
			if _, ok := fields["description"]; ok {
				sawDescription.Store(true)
			}
			var update client.UpdateServerInput
			_ = json.Unmarshal(raw, &update)
			if update.Description != nil {
				api.Description = *update.Description
			}
			copied := *api
			_ = json.NewEncoder(w).Encode(&copied)
		case r.Method == http.MethodGet:
			copied := *api
			_ = json.NewEncoder(w).Encode(&copied)
		case r.Method == http.MethodPost:
			t.Errorf("unexpected POST %s", r.URL.Path)
			http.Error(w, `{"message":"unexpected"}`, http.StatusNotFound)
		default:
			http.Error(w, `{"message":"unexpected"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	ctx := context.Background()
	res := &serverResource{client: client.New(srv.URL, "test-token")}
	res.client.CoolifyVersion = "4.7.14"
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schemaResp.Diagnostics)
	}

	base := serverResourceModel{
		Timeouts: timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
		})},
		UUID:                          types.StringValue(api.UUID),
		Name:                          types.StringValue(api.Name),
		Description:                   types.StringValue("before"),
		IP:                            types.StringValue("203.0.113.10"),
		Port:                          types.Int64Value(22),
		User:                          types.StringValue("root"),
		PrivateKeyUUID:                types.StringValue("dddd0002-0002-4000-8000-000000000002"),
		RestorePreviousIP:             types.BoolValue(true),
		SSHHostKeyFingerprints:        types.ListNull(types.StringType),
		SSHHostKeyPendingFingerprints: types.ListNull(types.StringType),
	}
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, &base); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}

	unknown := base
	unknown.IP = types.StringUnknown()
	unknownPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := unknownPlan.Set(ctx, &unknown); diags.HasError() {
		t.Fatalf("unknown plan: %v", diags)
	}
	cfgModel := unknown
	cfgPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := cfgPlan.Set(ctx, &cfgModel); diags.HasError() {
		t.Fatalf("config: %v", diags)
	}
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: cfgPlan.Raw}
	modResp := &resource.ModifyPlanResponse{Plan: unknownPlan}
	res.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: cfg, Plan: unknownPlan, State: state}, modResp)
	if modResp.Diagnostics.HasError() {
		t.Fatalf("modify plan: %v", modResp.Diagnostics)
	}
	var planned serverResourceModel
	if diags := modResp.Plan.Get(ctx, &planned); diags.HasError() {
		t.Fatalf("read plan: %v", diags)
	}
	if !planned.IP.IsUnknown() {
		t.Fatal("ModifyPlan rewrote an unknown ip")
	}

	applyPlan := base
	applyPlan.IP = types.StringValue("1.2.3.4")
	applyPlan.Description = types.StringValue("after")
	applyPlan.RestorePreviousIP = types.BoolValue(planFlag)
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, &applyPlan); diags.HasError() {
		t.Fatalf("apply plan: %v", diags)
	}
	resp := &resource.UpdateResponse{State: state}
	res.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update: %v", resp.Diagnostics)
	}
	var got serverResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.IP.ValueString() != "1.2.3.4" {
		t.Fatalf("state ip = %s, want planned placeholder 1.2.3.4 (API address is an inconsistent result)", got.IP.ValueString())
	}
	if !sawDescription.Load() {
		t.Fatal("PATCH did not include description")
	}
	if sawIP.Load() {
		t.Fatal("PATCH included ip")
	}
	if got.RestorePreviousIP.ValueBool() != planFlag {
		t.Fatalf("restore_previous_ip = %v, want %v", got.RestorePreviousIP.ValueBool(), planFlag)
	}
}

func TestOmitRestoredPlaceholderIP(t *testing.T) {
	t.Parallel()
	description := "x"
	placeholder := "1.2.3.4"
	input := client.UpdateServerInput{IP: &placeholder, Description: &description}
	omitRestoredPlaceholderIP(types.StringValue(placeholder), types.StringValue("203.0.113.10"), &input)
	if input.IP != nil {
		t.Fatal("placeholder ip was left on the PATCH")
	}
	if input.Description == nil {
		t.Fatal("description was cleared with ip")
	}
	real := "198.51.100.20"
	input.IP = &real
	omitRestoredPlaceholderIP(types.StringValue(real), types.StringValue("203.0.113.10"), &input)
	if input.IP == nil || *input.IP != real {
		t.Fatal("non-placeholder ip was dropped")
	}
}

func TestKeepRestoredServerIP(t *testing.T) {
	t.Parallel()
	placeholder := types.StringValue("1.2.3.4")
	restored := types.StringValue("203.0.113.10")
	if got := keepRestoredServerIP(placeholder, restored, placeholder); got.ValueString() != restored.ValueString() {
		t.Fatalf("placeholder config planned %s, want the restored address", got.ValueString())
	}
	real := types.StringValue("198.51.100.20")
	if got := keepRestoredServerIP(real, restored, real); got.ValueString() != real.ValueString() {
		t.Fatalf("real config planned %s, want the configured address", got.ValueString())
	}
}

package integrationtoken

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIntegrationTokenResource_CreateRejectsUnresolvedInfisicalClientID(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		clientID types.String
	}{
		{name: "unknown", clientID: types.StringUnknown()},
		{name: "empty", clientID: types.StringValue("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var apiRequests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				apiRequests.Add(1)
				http.NotFound(w, req)
			}))
			defer srv.Close()

			ctx := context.Background()
			res := &integrationTokenResource{client: client.New(srv.URL, "test-token")}
			res.client.CoolifyVersion = "4.6.0"
			var schemaResp fwresource.SchemaResponse
			res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
			if schemaResp.Diagnostics.HasError() {
				t.Fatalf("schema: %v", schemaResp.Diagnostics.Errors())
			}

			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			planModel := integrationTokenModel{
				UUID:              types.StringUnknown(),
				Name:              types.StringValue("infisical"),
				Provider:          types.StringValue("infisical"),
				Token:             types.StringValue("infisical-token"),
				Capabilities:      types.ListNull(types.StringType),
				AutomaticDNS:      types.BoolNull(),
				ProxiedDNS:        types.BoolNull(),
				MetadataBaseURL:   types.StringValue("https://infisical.example"),
				MetadataClientID:  tc.clientID,
				MetadataNamespace: types.StringNull(),
				MetadataTimeout:   types.Int64Null(),
				DNSZonesCount:     types.Int64Unknown(),
				ZonesSyncedAt:     types.StringUnknown(),
				CreatedAt:         types.StringUnknown(),
				UpdatedAt:         types.StringUnknown(),
			}
			if diags := plan.Set(ctx, planModel); diags.HasError() {
				t.Fatalf("plan: %v", diags.Errors())
			}

			resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			res.Create(ctx, fwresource.CreateRequest{Plan: plan}, resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("expected unresolved Infisical client ID to fail during apply")
			}
			if got := resp.Diagnostics.Errors()[0].Summary(); got != "Missing Infisical client id" {
				t.Fatalf("diagnostic summary = %q, want missing Infisical client id", got)
			}
			if got := apiRequests.Load(); got != 0 {
				t.Fatalf("API request count = %d, want 0", got)
			}
		})
	}
}

func TestIntegrationTokenResource_UpdateRejectsUnresolvedInfisicalClientID(t *testing.T) {
	t.Parallel()

	var apiRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		apiRequests.Add(1)
		http.NotFound(w, req)
	}))
	defer srv.Close()

	ctx := context.Background()
	res := &integrationTokenResource{client: client.New(srv.URL, "test-token")}
	res.client.CoolifyVersion = "4.6.0"
	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schemaResp.Diagnostics.Errors())
	}

	planModel := integrationTokenModel{
		UUID:              types.StringValue("11111111-1111-4111-8111-111111111111"),
		Name:              types.StringValue("infisical"),
		Provider:          types.StringValue("infisical"),
		Token:             types.StringValue("infisical-token"),
		Capabilities:      types.ListNull(types.StringType),
		AutomaticDNS:      types.BoolNull(),
		ProxiedDNS:        types.BoolNull(),
		MetadataBaseURL:   types.StringValue("https://infisical.example"),
		MetadataClientID:  types.StringUnknown(),
		MetadataNamespace: types.StringNull(),
		MetadataTimeout:   types.Int64Null(),
		DNSZonesCount:     types.Int64Null(),
		ZonesSyncedAt:     types.StringNull(),
		CreatedAt:         types.StringNull(),
		UpdatedAt:         types.StringNull(),
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, planModel); diags.HasError() {
		t.Fatalf("plan: %v", diags.Errors())
	}

	stateModel := planModel
	stateModel.MetadataClientID = types.StringValue("previous-client-id")
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, stateModel); diags.HasError() {
		t.Fatalf("state: %v", diags.Errors())
	}

	resp := &fwresource.UpdateResponse{State: state}
	res.Update(ctx, fwresource.UpdateRequest{Plan: plan, State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected unresolved Infisical client ID to fail during apply")
	}
	if got := resp.Diagnostics.Errors()[0].Summary(); got != "Missing Infisical client id" {
		t.Fatalf("diagnostic summary = %q, want missing Infisical client id", got)
	}
	if got := apiRequests.Load(); got != 0 {
		t.Fatalf("API request count = %d, want 0", got)
	}
}

func TestIntegrationTokenResource_CreateRejectsUnresolvedBaseURL(t *testing.T) {
	t.Parallel()

	var apiRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		apiRequests.Add(1)
		http.NotFound(w, req)
	}))
	defer srv.Close()

	ctx := context.Background()
	res := &integrationTokenResource{client: client.New(srv.URL, "test-token")}
	res.client.CoolifyVersion = "4.6.0"
	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schemaResp.Diagnostics.Errors())
	}

	planModel := integrationTokenModel{
		UUID:              types.StringUnknown(),
		Name:              types.StringValue("infisical"),
		Provider:          types.StringValue("infisical"),
		Token:             types.StringValue("infisical-token"),
		Capabilities:      types.ListNull(types.StringType),
		AutomaticDNS:      types.BoolNull(),
		ProxiedDNS:        types.BoolNull(),
		MetadataBaseURL:   types.StringUnknown(),
		MetadataClientID:  types.StringValue("client-id"),
		MetadataNamespace: types.StringNull(),
		MetadataTimeout:   types.Int64Null(),
		DNSZonesCount:     types.Int64Unknown(),
		ZonesSyncedAt:     types.StringUnknown(),
		CreatedAt:         types.StringUnknown(),
		UpdatedAt:         types.StringUnknown(),
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, planModel); diags.HasError() {
		t.Fatalf("plan: %v", diags.Errors())
	}
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Create(ctx, fwresource.CreateRequest{Plan: plan}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected unresolved base URL to fail during apply")
	}
	if got := resp.Diagnostics.Errors()[0].Summary(); got != "Missing secret-manager URL" {
		t.Fatalf("diagnostic summary = %q", got)
	}
	if got := apiRequests.Load(); got != 0 {
		t.Fatalf("API request count = %d, want 0", got)
	}
}

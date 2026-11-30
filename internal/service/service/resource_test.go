package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	servicepkg "github.com/coolify-terraform/terraform-provider-coolify/internal/service/service"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// expectedWritableServiceUpdateKeys lists the JSON keys that UpdateServiceInput
// must expose. These match the 8 fields accepted by
// ServicesController::update_by_uuid in the Coolify API.
var expectedWritableServiceUpdateKeys = []string{
	"connect_to_docker_network",
	"description",
	"docker_compose_raw",
	"force_domain_override",
	"include_coolify_default_variables",
	"instant_deploy",
	"is_container_label_escape_enabled",
	"name",
	"redact_all_env_values_in_logs",
	"urls",
}

func TestUpdateServiceInput_PublicPatchSurfaceMatchesExpectedKeys(t *testing.T) {
	t.Parallel()
	updateType := reflect.TypeOf(client.UpdateServiceInput{})
	actualKeys := make([]string, 0, updateType.NumField())
	for i := 0; i < updateType.NumField(); i++ {
		key, _, _ := strings.Cut(updateType.Field(i).Tag.Get("json"), ",")
		if key == "" || key == "-" {
			continue
		}
		actualKeys = append(actualKeys, key)
	}
	sort.Strings(actualKeys)
	if !reflect.DeepEqual(actualKeys, expectedWritableServiceUpdateKeys) {
		t.Fatalf("UpdateServiceInput PATCH keys = %v, want %v", actualKeys, expectedWritableServiceUpdateKeys)
	}
}

// Regression: Coolify update_by_uuid does not allow destination_uuid; create-only.
func TestUpdateServiceInput_NoDestinationUUID(t *testing.T) {
	t.Parallel()
	for _, k := range expectedWritableServiceUpdateKeys {
		if k == "destination_uuid" {
			t.Fatal("UpdateServiceInput must not include destination_uuid (create-only field)")
		}
	}
	updateType := reflect.TypeOf(client.UpdateServiceInput{})
	for i := 0; i < updateType.NumField(); i++ {
		key, _, _ := strings.Cut(updateType.Field(i).Tag.Get("json"), ",")
		if key == "destination_uuid" {
			t.Fatal("UpdateServiceInput JSON tag destination_uuid found; remove it")
		}
	}
}

const serviceTestConfig = `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"
}
`

func serviceConfig(serverURL string) string {
	return acctest.ProviderBlockForURL(serverURL) + serviceTestConfig
}

// serviceURLEntry mirrors the service URL model shape for test state structs.
type serviceURLEntry struct {
	Name types.String `tfsdk:"name"`
	URL  types.String `tfsdk:"url"`
}

type mockServiceState struct {
	mu          sync.Mutex
	uuid        string
	name        string
	description string
	deleted     bool
}

func newMockServiceServer() (*httptest.Server, *mockServiceState) {
	state := &mockServiceState{
		uuid: "dddd0001-0001-4000-8000-000000000001",
		name: "plausible-svc",
	}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		state.mu.Lock()
		defer state.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
				return
			}
			for _, field := range []string{"project_uuid", "server_uuid"} {
				if _, ok := body[field]; !ok {
					http.Error(w, fmt.Sprintf(`{"error":"missing required field: %s"}`, field), http.StatusUnprocessableEntity)
					return
				}
			}
			// Must have either type or docker_compose_raw
			_, hasType := body["type"]
			_, hasCompose := body["docker_compose_raw"]
			if !hasType && !hasCompose {
				http.Error(w, `{"error":"one of type or docker_compose_raw is required"}`, http.StatusUnprocessableEntity)
				return
			}
			if hasType && hasCompose {
				http.Error(w, `{"message":"You cannot provide both service type and docker_compose_raw."}`, http.StatusUnprocessableEntity)
				return
			}
			if v, ok := body["name"].(string); ok && v != "" {
				state.name = v
			}
			if v, ok := body["description"].(string); ok {
				state.description = v
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": state.uuid})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if state.deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             state.uuid,
				"name":             state.name,
				"description":      state.description,
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"type":             "plausible",
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if r.URL.RawQuery != "" {
				http.Error(w, `{"message":"default destroy must omit delete_backups"}`, http.StatusBadRequest)
				return
			}
			state.deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/servers/") && strings.HasSuffix(r.URL.Path, "/resources"):
			const defaultServerUUID = "bbbb0001-0001-4000-8000-000000000001"
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			serverUUID := ""
			if len(parts) >= 4 {
				serverUUID = parts[3]
			}
			if serverUUID == defaultServerUUID {
				json.NewEncoder(w).Encode([]map[string]string{
					{"uuid": state.uuid, "name": state.name, "type": "service"},
				})
			} else {
				json.NewEncoder(w).Encode([]map[string]string{})
			}

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	return srv, state
}

func TestServiceResource_CreateImport(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             acctest.CheckDestroy(srv.URL, "coolify_service", "/api/v1/services/"),
		Steps: []resource.TestStep{
			// Create
			{
				Config: serviceConfig(srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "dddd0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("coolify_service.test", "name", "plausible-svc"),
					resource.TestCheckResourceAttr("coolify_service.test", "type", "plausible"),
					resource.TestCheckResourceAttr("coolify_service.test", "environment_name", "production"),
					resource.TestCheckResourceAttr("coolify_service.test", "instant_deploy", "false"),
				),
			},
			// Idempotency
			{
				Config:             serviceConfig(srv.URL),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			// Import
			{
				ResourceName:      "coolify_service.test",
				ImportState:       true,
				ImportStateId:     "dddd0001-0001-4000-8000-000000000001",
				ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore: []string{"project_uuid", "server_uuid", "environment_name", "type"},
			},
		},
	})
}

func TestServiceResource_ImportUUIDOnlySeedsEnvironmentName(t *testing.T) {
	t.Parallel()

	res := servicepkg.NewResource()
	ctx := context.Background()
	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema errors: %v", schemaResp.Diagnostics.Errors())
	}

	importer, ok := res.(fwresource.ResourceWithImportState)
	if !ok {
		t.Fatal("service resource does not implement ResourceWithImportState")
	}

	resp := &fwresource.ImportStateResponse{
		State: tfsdk.State{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
		},
	}
	importer.ImportState(ctx, fwresource.ImportStateRequest{
		ID: "dddd0001-0001-4000-8000-000000000001",
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected import errors: %v", resp.Diagnostics.Errors())
	}

	var envName types.String
	getDiags := resp.State.GetAttribute(ctx, path.Root("environment_name"), &envName)
	if getDiags.HasError() {
		t.Fatalf("reading environment_name: %v", getDiags.Errors())
	}
	if envName.ValueString() != "production" {
		t.Fatalf("environment_name = %q, want production", envName.ValueString())
	}
}

func TestServiceResource_ImportBadSimpleUUID(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
			},
			{
				ResourceName:  "coolify_service.test",
				ImportState:   true,
				ImportStateId: "not-a-uuid",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
		},
	})
}

func TestServiceResource_CreateReadBackFailurePreservesState(t *testing.T) {
	t.Parallel()
	state := &mockServiceState{uuid: "dddd0009-0009-4000-8000-000000000009", name: "plausible-svc"}
	var forceReadFailure atomic.Bool
	var posts atomic.Int32
	var deletes atomic.Int32

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		state.mu.Lock()
		defer state.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body struct {
				Type string `json:"type"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
				return
			}
			if body.Type != "plausible" {
				http.Error(w, `{"error":"unexpected type"}`, http.StatusUnprocessableEntity)
				return
			}
			// The first create arms a read failure that stays up through HTTP
			// retries. Later creates (the tainted replace) must be readable.
			// Clear deleted so the post-create GET is not a 404 from the
			// destroy that just ran. Delete polls until GET is not found.
			if posts.Add(1) == 1 {
				forceReadFailure.Store(true)
			}
			state.deleted = false
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": state.uuid})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if state.deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			if forceReadFailure.Load() {
				http.Error(w, `{"error":"boom"}`, http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             state.uuid,
				"name":             state.name,
				"description":      state.description,
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"type":             "plausible",
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			deletes.Add(1)
			state.deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
				// Terraform prints unknown-state errors before the provider
				// diagnostic. A substring match stays green when both appear.
				ExpectError: regexp.MustCompile(`(?s)\AError running apply: exit status 1\s+Error: Service created but refresh failed\b`),
			},
			{
				PreConfig: func() { forceReadFailure.Store(false) },
				Config:    serviceConfig(srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "type", "plausible"),
					resource.TestCheckResourceAttr("coolify_service.test", "name", "plausible-svc"),
					func(*terraform.State) error {
						if posts.Load() != 2 {
							return fmt.Errorf("posts = %d, want 2", posts.Load())
						}
						if deletes.Load() != 1 {
							return fmt.Errorf("deletes = %d, want 1 (state was not saved if this is 0)", deletes.Load())
						}
						return nil
					},
				),
			},
		},
	})
}

func TestDeleteService_AddsWarningWhenPollingTimesOut(t *testing.T) {
	t.Parallel()

	const uuid = "svc-delete-timeout-uuid"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", uuid):
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", uuid):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"uuid":"` + uuid + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"test"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := client.New(srv.URL, "test-token")
	// Use a timeout long enough for the DELETE request to succeed but short
	// enough that PollUntilDeleted gives up before the resource disappears
	// (the mock always returns 200, so the resource never actually goes away).
	// The previous 10ms timeout caused flakes under concurrent test load
	// because the retryablehttp client couldn't complete even the DELETE.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	res := servicepkg.NewResource()
	cfgRes, ok := res.(fwresource.ResourceWithConfigure)
	if !ok {
		t.Fatal("service resource does not implement ResourceWithConfigure")
	}
	var cfgResp fwresource.ConfigureResponse
	cfgRes.Configure(ctx, fwresource.ConfigureRequest{ProviderData: c}, &cfgResp)
	if cfgResp.Diagnostics.HasError() {
		t.Fatalf("unexpected configure errors: %v", cfgResp.Diagnostics.Errors())
	}

	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema errors: %v", schemaResp.Diagnostics.Errors())
	}

	state := tfsdk.State{Schema: schemaResp.Schema}
	setDiags := state.Set(ctx, struct {
		Timeouts                       timeouts.Value    `tfsdk:"timeouts"`
		UUID                           types.String      `tfsdk:"uuid"`
		Name                           types.String      `tfsdk:"name"`
		Description                    types.String      `tfsdk:"description"`
		ProjectUUID                    types.String      `tfsdk:"project_uuid"`
		ServerUUID                     types.String      `tfsdk:"server_uuid"`
		DestinationUUID                types.String      `tfsdk:"destination_uuid"`
		EnvironmentName                types.String      `tfsdk:"environment_name"`
		EnvironmentUUID                types.String      `tfsdk:"environment_uuid"`
		Type                           types.String      `tfsdk:"type"`
		Status                         types.String      `tfsdk:"status"`
		DockerCompose                  types.String      `tfsdk:"docker_compose"`
		DockerComposeRaw               types.String      `tfsdk:"docker_compose_raw"`
		ConnectToNetwork               types.Bool        `tfsdk:"connect_to_docker_network"`
		IsContainerLabelEscapeEnabled  types.Bool        `tfsdk:"is_container_label_escape_enabled"`
		RedactAllEnvValuesInLogs       types.Bool        `tfsdk:"redact_all_env_values_in_logs"`
		IncludeCoolifyDefaultVariables types.Bool        `tfsdk:"include_coolify_default_variables"`
		ConfigHash                     types.String      `tfsdk:"config_hash"`
		InstantDeploy                  types.Bool        `tfsdk:"instant_deploy"`
		DeleteBackups                  types.Bool        `tfsdk:"delete_backups"`
		URLs                           []serviceURLEntry `tfsdk:"urls"`
		ForceDomainOverride            types.Bool        `tfsdk:"force_domain_override"`
	}{
		Timeouts: timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
			"delete": types.StringType,
		})},
		UUID:                          types.StringValue(uuid),
		Name:                          types.StringNull(),
		Description:                   types.StringNull(),
		ProjectUUID:                   types.StringNull(),
		ServerUUID:                    types.StringNull(),
		DestinationUUID:               types.StringNull(),
		EnvironmentName:               types.StringNull(),
		EnvironmentUUID:               types.StringNull(),
		Type:                          types.StringNull(),
		Status:                        types.StringNull(),
		DockerCompose:                 types.StringNull(),
		DockerComposeRaw:              types.StringNull(),
		ConnectToNetwork:              types.BoolNull(),
		IsContainerLabelEscapeEnabled: types.BoolNull(),
		RedactAllEnvValuesInLogs:      types.BoolNull(),
		ConfigHash:                    types.StringNull(),
		InstantDeploy:                 types.BoolNull(),
		URLs:                          nil,
		ForceDomainOverride:           types.BoolNull(),
	})
	if setDiags.HasError() {
		t.Fatalf("unexpected state set errors: %v", setDiags.Errors())
	}

	resp := &fwresource.DeleteResponse{State: state}
	res.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected delete error when resource is still present after polling")
	}
	if resp.Diagnostics.WarningsCount() != 0 {
		t.Fatalf("expected no warnings, got %d", resp.Diagnostics.WarningsCount())
	}
	got := resp.Diagnostics.Errors()[0]
	if got.Summary() != "Error deleting resource" {
		t.Fatalf("error summary = %q, want %q", got.Summary(), "Error deleting resource")
	}
	if !strings.Contains(got.Detail(), uuid) {
		t.Fatalf("error detail %q does not mention uuid %s", got.Detail(), uuid)
	}
	if !strings.Contains(got.Detail(), "keep it in state") {
		t.Fatalf("error detail %q does not say Terraform will keep state", got.Detail())
	}
}

func TestDeleteService_ErrorsWhenGetReturnsEmptyBody(t *testing.T) {
	t.Parallel()

	const uuid = "svc-delete-empty-body-uuid"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", uuid):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"message":"deleted"}`))
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", uuid):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"test"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := client.New(srv.URL, "test-token")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	res := servicepkg.NewResource()
	cfgRes, ok := res.(fwresource.ResourceWithConfigure)
	if !ok {
		t.Fatal("service resource does not implement ResourceWithConfigure")
	}
	var cfgResp fwresource.ConfigureResponse
	cfgRes.Configure(ctx, fwresource.ConfigureRequest{ProviderData: c}, &cfgResp)
	if cfgResp.Diagnostics.HasError() {
		t.Fatalf("unexpected configure errors: %v", cfgResp.Diagnostics.Errors())
	}

	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema errors: %v", schemaResp.Diagnostics.Errors())
	}

	state := tfsdk.State{Schema: schemaResp.Schema}
	setDiags := state.Set(ctx, struct {
		Timeouts                       timeouts.Value    `tfsdk:"timeouts"`
		UUID                           types.String      `tfsdk:"uuid"`
		Name                           types.String      `tfsdk:"name"`
		Description                    types.String      `tfsdk:"description"`
		ProjectUUID                    types.String      `tfsdk:"project_uuid"`
		ServerUUID                     types.String      `tfsdk:"server_uuid"`
		DestinationUUID                types.String      `tfsdk:"destination_uuid"`
		EnvironmentName                types.String      `tfsdk:"environment_name"`
		EnvironmentUUID                types.String      `tfsdk:"environment_uuid"`
		Type                           types.String      `tfsdk:"type"`
		Status                         types.String      `tfsdk:"status"`
		DockerCompose                  types.String      `tfsdk:"docker_compose"`
		DockerComposeRaw               types.String      `tfsdk:"docker_compose_raw"`
		ConnectToNetwork               types.Bool        `tfsdk:"connect_to_docker_network"`
		IsContainerLabelEscapeEnabled  types.Bool        `tfsdk:"is_container_label_escape_enabled"`
		RedactAllEnvValuesInLogs       types.Bool        `tfsdk:"redact_all_env_values_in_logs"`
		IncludeCoolifyDefaultVariables types.Bool        `tfsdk:"include_coolify_default_variables"`
		ConfigHash                     types.String      `tfsdk:"config_hash"`
		InstantDeploy                  types.Bool        `tfsdk:"instant_deploy"`
		DeleteBackups                  types.Bool        `tfsdk:"delete_backups"`
		URLs                           []serviceURLEntry `tfsdk:"urls"`
		ForceDomainOverride            types.Bool        `tfsdk:"force_domain_override"`
	}{
		Timeouts: timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
			"delete": types.StringType,
		})},
		UUID:                          types.StringValue(uuid),
		Name:                          types.StringNull(),
		Description:                   types.StringNull(),
		ProjectUUID:                   types.StringNull(),
		ServerUUID:                    types.StringNull(),
		DestinationUUID:               types.StringNull(),
		EnvironmentName:               types.StringNull(),
		EnvironmentUUID:               types.StringNull(),
		Type:                          types.StringNull(),
		Status:                        types.StringNull(),
		DockerCompose:                 types.StringNull(),
		DockerComposeRaw:              types.StringNull(),
		ConnectToNetwork:              types.BoolNull(),
		IsContainerLabelEscapeEnabled: types.BoolNull(),
		RedactAllEnvValuesInLogs:      types.BoolNull(),
		ConfigHash:                    types.StringNull(),
		InstantDeploy:                 types.BoolNull(),
		URLs:                          nil,
		ForceDomainOverride:           types.BoolNull(),
	})
	if setDiags.HasError() {
		t.Fatalf("unexpected state set errors: %v", setDiags.Errors())
	}

	resp := &fwresource.DeleteResponse{State: state}
	start := time.Now()
	res.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
	elapsed := time.Since(start)

	if !resp.Diagnostics.HasError() {
		t.Fatalf("expected delete error when GET after DELETE returns empty JSON, got warnings=%v", resp.Diagnostics.Warnings())
	}
	if elapsed > time.Second {
		t.Fatalf("delete polling should fail on empty GET immediately, took %s", elapsed)
	}
	if resp.State.Raw.IsNull() {
		t.Fatal("expected Terraform state to remain after delete poll error")
	}
	var remainingUUID types.String
	getDiags := resp.State.GetAttribute(ctx, path.Root("uuid"), &remainingUUID)
	if getDiags.HasError() {
		t.Fatalf("reading remaining uuid: %v", getDiags.Errors())
	}
	if remainingUUID.ValueString() != uuid {
		t.Fatalf("state uuid = %q, want %q (Terraform must keep state)", remainingUUID.ValueString(), uuid)
	}
}

func TestServiceResource_Disappears(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	deleted := false
	svcUUID := "svc-disappear-uuid-001"

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": svcUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             svcUUID,
				"name":             "disappearing-svc",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"type":             "plausible",
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			w.WriteHeader(http.StatusOK)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_service.test", "uuid"),
					acctest.CheckResourceDisappears(srv.URL, "coolify_service.test", "/api/v1/services/"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestServiceResource_Update(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	currentDesc := "initial description"
	deleted := false

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": "svc-uuid-1"})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			if v, ok := body["description"].(string); ok {
				currentDesc = v
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             "svc-uuid-1",
				"name":             "plausible-svc",
				"description":      currentDesc,
				"type":             "plausible",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
			})

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/services/svc-uuid-"):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             "svc-uuid-1",
				"name":             "plausible-svc",
				"description":      currentDesc,
				"type":             "plausible",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
			})

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	baseConfig := func(desc string) string {
		return acctest.ProviderBlockForURL(srv.URL) + fmt.Sprintf(`
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"
  description  = %q
}
`, desc)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: baseConfig("initial description"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "svc-uuid-1"),
					resource.TestCheckResourceAttr("coolify_service.test", "description", "initial description"),
				),
			},
			{
				Config: baseConfig("updated description"),
				Check: resource.ComposeAggregateTestCheckFunc(
					// UUID stays the same, proving in-place update (no destroy+recreate).
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "svc-uuid-1"),
					resource.TestCheckResourceAttr("coolify_service.test", "description", "updated description"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_UpdateBoolFields
// ---------------------------------------------------------------------------

func TestServiceResource_UpdateBoolFields(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	labelEscape := false
	connectToNetwork := true
	deleted := false

	svcResponse := func() map[string]interface{} {
		return map[string]interface{}{
			"uuid":                              "svc-bool-uuid-1",
			"name":                              "plausible-svc",
			"type":                              "plausible",
			"project_uuid":                      "aaaa0001-0001-4000-8000-000000000001",
			"server_uuid":                       "bbbb0001-0001-4000-8000-000000000001",
			"environment_name":                  "production",
			"connect_to_docker_network":         connectToNetwork,
			"is_container_label_escape_enabled": labelEscape,
		}
	}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			connect, ok := body["connect_to_docker_network"].(bool)
			if !ok || !connect {
				t.Errorf("POST /api/v1/services missing connect_to_docker_network=true: %v", body)
			}
			escape, ok := body["is_container_label_escape_enabled"].(bool)
			if !ok || escape {
				t.Errorf("POST /api/v1/services missing is_container_label_escape_enabled=false: %v", body)
			}
			if ok {
				labelEscape = escape
			}
			if v, ok := body["connect_to_docker_network"].(bool); ok {
				connectToNetwork = v
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": "svc-bool-uuid-1"})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			if v, ok := body["is_container_label_escape_enabled"].(bool); ok {
				labelEscape = v
			}
			if v, ok := body["connect_to_docker_network"].(bool); ok {
				connectToNetwork = v
			}
			json.NewEncoder(w).Encode(svcResponse())

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/services/svc-bool-uuid-"):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(svcResponse())

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	configFn := func(escape bool) string {
		return acctest.ProviderBlockForURL(srv.URL) + fmt.Sprintf(`
resource "coolify_service" "test" {
  project_uuid                       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid                        = "bbbb0001-0001-4000-8000-000000000001"
  type                               = "plausible"
  connect_to_docker_network          = true
  is_container_label_escape_enabled  = %t
}
`, escape)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: configFn(false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "svc-bool-uuid-1"),
					resource.TestCheckResourceAttr("coolify_service.test", "connect_to_docker_network", "true"),
					resource.TestCheckResourceAttr("coolify_service.test", "is_container_label_escape_enabled", "false"),
				),
			},
			{
				Config: configFn(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "svc-bool-uuid-1"),
					resource.TestCheckResourceAttr("coolify_service.test", "connect_to_docker_network", "true"),
					resource.TestCheckResourceAttr("coolify_service.test", "is_container_label_escape_enabled", "true"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_ImportCompound
// ---------------------------------------------------------------------------

func TestServiceResource_ImportCompound(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	const (
		projUUID = "aaaa0001-0001-4000-8000-000000000001"
		srvUUID  = "bbbb0001-0001-4000-8000-000000000001"
		svcUUID  = "dddd0001-0001-4000-8000-000000000001"
		envName  = "production"
	)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
			},
			{
				ResourceName:  "coolify_service.test",
				ImportState:   true,
				ImportStateId: projUUID + ":" + srvUUID + ":" + envName + ":" + svcUUID,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 state, got %d", len(states))
					}
					attrs := states[0].Attributes
					checks := map[string]string{
						"project_uuid":     projUUID,
						"server_uuid":      srvUUID,
						"environment_name": envName,
						"uuid":             svcUUID,
					}
					for k, want := range checks {
						if got := attrs[k]; got != want {
							return fmt.Errorf("attribute %s = %q, want %q", k, got, want)
						}
					}
					return nil
				},
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_ImportCompoundWrongServer
// ---------------------------------------------------------------------------

func TestServiceResource_ImportCompoundWrongServer(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	const (
		projUUID     = "aaaa0001-0001-4000-8000-000000000001"
		wrongSrvUUID = "bbbb0002-0002-4000-8000-000000000002"
		svcUUID      = "dddd0001-0001-4000-8000-000000000001"
		envName      = "production"
	)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
			},
			{
				ResourceName:  "coolify_service.test",
				ImportState:   true,
				ImportStateId: projUUID + ":" + wrongSrvUUID + ":" + envName + ":" + svcUUID,
				ExpectError:   regexp.MustCompile(`is not deployed on server`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_ImportCompoundBadParts
// ---------------------------------------------------------------------------

func TestServiceResource_ImportCompoundBadParts(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
			},
			{
				ResourceName:  "coolify_service.test",
				ImportState:   true,
				ImportStateId: "a:b:c",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_ImportCompoundEmptyEnv
// ---------------------------------------------------------------------------

func TestServiceResource_ImportCompoundEmptyEnv(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
			},
			{
				ResourceName:  "coolify_service.test",
				ImportState:   true,
				ImportStateId: "aaaa0001-0001-4000-8000-000000000001:bbbb0001-0001-4000-8000-000000000001::dddd0001-0001-4000-8000-000000000001",
				ExpectError:   regexp.MustCompile(`environment_name must not be empty`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_MutualExclusivity_TypeAndCompose
// ---------------------------------------------------------------------------

func TestServiceResource_MutualExclusivity_TypeAndCompose(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid        = "bbbb0001-0001-4000-8000-000000000001"
  type               = "plausible"
  docker_compose_raw = "version: '3'\nservices:\n  web:\n    image: nginx\n"
}
`,
				ExpectError: regexp.MustCompile(`(?i)mutually exclusive|conflicting`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_MissingTypeAndCompose
// ---------------------------------------------------------------------------

func TestServiceResource_MissingTypeAndCompose(t *testing.T) {
	t.Parallel()
	srv, _ := newMockServiceServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}
`,
				ExpectError: regexp.MustCompile(`(?i)must be set|missing required`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_ComposeCreate
// ---------------------------------------------------------------------------

func newComposeAwareMockServer() (*httptest.Server, *mockServiceState) {
	state := &mockServiceState{
		uuid: "dddd0002-0002-4000-8000-000000000002",
		name: "custom-compose-svc",
	}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		state.mu.Lock()
		defer state.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"bad body"}`, http.StatusBadRequest)
				return
			}
			// Verify docker_compose_raw was sent (not type)
			if _, ok := body["docker_compose_raw"]; !ok {
				http.Error(w, `{"error":"docker_compose_raw required"}`, http.StatusUnprocessableEntity)
				return
			}
			if v, ok := body["name"].(string); ok && v != "" {
				state.name = v
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": state.uuid})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if state.deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":               state.uuid,
				"name":               state.name,
				"project_uuid":       "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":        "bbbb0001-0001-4000-8000-000000000001",
				"environment_name":   "production",
				"type":               "custom",
				"docker_compose_raw": "version: '3'\nservices:\n  web:\n    image: nginx\n",
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			state.deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	return srv, state
}

func TestServiceResource_ComposeCreate(t *testing.T) {
	t.Parallel()
	srv, _ := newComposeAwareMockServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid        = "bbbb0001-0001-4000-8000-000000000001"
  docker_compose_raw = "version: '3'\nservices:\n  web:\n    image: nginx\n"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", "dddd0002-0002-4000-8000-000000000002"),
					resource.TestCheckResourceAttr("coolify_service.test", "name", "custom-compose-svc"),
				),
			},
			// Idempotency
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid        = "bbbb0001-0001-4000-8000-000000000001"
  docker_compose_raw = "version: '3'\nservices:\n  web:\n    image: nginx\n"
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_WithURLs
// ---------------------------------------------------------------------------

func TestServiceResource_WithURLs(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	deleted := false
	svcUUID := "svc-urls-uuid-001"
	var lastURLs []map[string]interface{}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			if urls, ok := body["urls"].([]interface{}); ok {
				lastURLs = nil
				for _, u := range urls {
					if m, ok := u.(map[string]interface{}); ok {
						lastURLs = append(lastURLs, m)
					}
				}
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": svcUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			// Coolify GET applications is unordered (#818). Do not echo POST order.
			apps := make([]map[string]interface{}, 0, len(lastURLs))
			for _, u := range lastURLs {
				apps = append(apps, map[string]interface{}{
					"name": u["name"],
					"fqdn": u["url"],
				})
			}
			sort.Slice(apps, func(i, j int) bool {
				ni, _ := apps[i]["name"].(string)
				nj, _ := apps[j]["name"].(string)
				return ni < nj
			})
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             svcUUID,
				"name":             "plausible-svc",
				"type":             "plausible",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"applications":     apps,
			})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			if urls, ok := body["urls"].([]interface{}); ok {
				lastURLs = nil
				for _, u := range urls {
					if m, ok := u.(map[string]interface{}); ok {
						lastURLs = append(lastURLs, m)
					}
				}
			}
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{"uuid": svcUUID})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			deleted = true
			w.WriteHeader(http.StatusOK)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"

  urls = [
    { name = "zebra", url = "https://zebra.example.com" },
    { name = "alpha", url = "https://alpha.example.com" },
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", svcUUID),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.#", "2"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.0.name", "zebra"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.0.url", "https://zebra.example.com"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.1.name", "alpha"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.1.url", "https://alpha.example.com"),
				),
			},
			// Idempotency
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"

  urls = [
    { name = "zebra", url = "https://zebra.example.com" },
    { name = "alpha", url = "https://alpha.example.com" },
  ]
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// TestServiceResource_URLsPreservesConfigOrder is the #818 regression:
// Coolify GET returns applications in a different order than HCL urls.
func TestServiceResource_URLsPreservesConfigOrder(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	deleted := false
	svcUUID := "svc-urls-order-001"

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			urls, ok := body["urls"].([]interface{})
			if !ok || len(urls) != 2 {
				t.Errorf("POST urls = %#v, want 2 entries", body["urls"])
			} else {
				first, _ := urls[0].(map[string]interface{})
				if first["name"] != "zebra" {
					t.Errorf("POST urls[0].name = %v, want zebra", first["name"])
				}
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": svcUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			// Alphabetical / insertion order, opposite of the HCL list.
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             svcUUID,
				"name":             "torrents",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"applications": []map[string]interface{}{
					{"name": "alpha", "fqdn": "https://alpha.example.com"},
					{"name": "zebra", "fqdn": "https://zebra.example.com"},
				},
			})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/v1/services/"):
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{"uuid": svcUUID})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", svcUUID):
			deleted = true
			w.WriteHeader(http.StatusOK)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	cfg := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid        = "bbbb0001-0001-4000-8000-000000000001"
  docker_compose_raw = "services:\n  alpha:\n    image: nginx\n  zebra:\n    image: nginx\n"

  urls = [
    { name = "zebra", url = "https://zebra.example.com" },
    { name = "alpha", url = "https://alpha.example.com" },
  ]
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", svcUUID),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.#", "2"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.0.name", "zebra"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.0.url", "https://zebra.example.com"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.1.name", "alpha"),
					resource.TestCheckResourceAttr("coolify_service.test", "urls.1.url", "https://alpha.example.com"),
				),
			},
			{
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestServiceResource_CreateAPIError
// ---------------------------------------------------------------------------

func TestServiceResource_EmptyNameStaysEmpty(t *testing.T) {
	t.Parallel()
	var deleted atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"dddd0001-0001-4000-8000-000000000001"}`))
	})
	mux.HandleFunc("GET /api/v1/services/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if deleted.Load() {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"uuid":%q,"name":"","description":"","project_uuid":"aaaa0001-0001-4000-8000-000000000001","server_uuid":"bbbb0001-0001-4000-8000-000000000001","environment_name":"production","type":"plausible"}`, r.PathValue("uuid"))
	})
	mux.HandleFunc("DELETE /api/v1/services/{uuid}", func(w http.ResponseWriter, _ *http.Request) {
		deleted.Store(true)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"deleted"}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	cfg := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"
  name         = ""
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: cfg,
			Check:  resource.TestCheckResourceAttr("coolify_service.test", "name", ""),
		}, {
			Config:             cfg,
			PlanOnly:           true,
			ExpectNonEmptyPlan: false,
		}},
	})
}

func TestServiceResource_DefaultVariablesPatchFailureKeepsService(t *testing.T) {
	t.Parallel()
	var posts, deletes atomic.Int32
	var failPatch atomic.Bool
	failPatch.Store(true)
	const id = "dddd0001-0001-4000-8000-000000000001"
	applied := false
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services", func(w http.ResponseWriter, _ *http.Request) {
		posts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"uuid":%q}`, id)
	})
	mux.HandleFunc("PATCH /api/v1/services/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if failPatch.Load() {
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
			return
		}
		var body struct {
			Include *bool `json:"include_coolify_default_variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Include == nil || !*body.Include {
			http.Error(w, `{"message":"include_coolify_default_variables was not sent"}`, http.StatusUnprocessableEntity)
			return
		}
		mu.Lock()
		applied = true
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"uuid":%q}`, id)
	})
	mux.HandleFunc("GET /api/v1/services/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if deletes.Load() > 0 {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		on := applied
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"uuid":%q,"name":"web","project_uuid":"aaaa0001-0001-4000-8000-000000000001","server_uuid":"bbbb0001-0001-4000-8000-000000000001","environment_name":"production","type":"plausible","include_coolify_default_variables":%t}`, r.PathValue("uuid"), on)
	})
	mux.HandleFunc("DELETE /api/v1/services/{uuid}", func(w http.ResponseWriter, _ *http.Request) {
		deletes.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.5.1"))
	defer srv.Close()
	cfg := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid                       = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid                        = "bbbb0001-0001-4000-8000-000000000001"
  type                               = "plausible"
  include_coolify_default_variables  = true
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:             cfg,
			ExpectNonEmptyPlan: true,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_service.test", "uuid", id),
				func(*terraform.State) error {
					if posts.Load() != 1 || deletes.Load() != 0 {
						return fmt.Errorf("posts=%d deletes=%d, want 1 and 0", posts.Load(), deletes.Load())
					}
					return nil
				},
			),
		}, {
			PreConfig: func() { failPatch.Store(false) },
			Config:    cfg,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_service.test", "include_coolify_default_variables", "true"),
				func(*terraform.State) error {
					if posts.Load() != 1 || deletes.Load() != 0 {
						return fmt.Errorf("posts=%d deletes=%d, want 1 and 0", posts.Load(), deletes.Load())
					}
					return nil
				},
			),
		}},
	})
}

func TestServiceResource_CreateAPIError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"validation failed"}`, http.StatusUnprocessableEntity)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  type         = "plausible"
}
`,
				ExpectError: regexp.MustCompile(`Error creating service`),
			},
		},
	})
}

// TestServiceResource_CreateSendsDestinationUUID ensures POST /services includes
// destination_uuid when set. Coolify create allows the field (both catalog and
// docker_compose_raw branches); update does not. GET omits it, so state preserves
// the configured value after apply.
func TestServiceResource_CreateSendsDestinationUUID(t *testing.T) {
	t.Parallel()
	const destUUID = "dddd0001-0001-4000-8000-000000000099"
	var gotBody map[string]interface{}
	state := &mockServiceState{
		uuid: "dddd0001-0001-4000-8000-000000000088",
		name: "plausible-dest",
	}
	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				http.Error(w, `{"error":"bad body"}`, http.StatusBadRequest)
				return
			}
			if v, ok := gotBody["name"].(string); ok && v != "" {
				state.name = v
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": state.uuid})
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if state.deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":             state.uuid,
				"name":             state.name,
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
				"type":             "plausible",
			})
		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			state.deleted = true
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/start") || strings.HasSuffix(r.URL.Path, "/stop")):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + fmt.Sprintf(`
resource "coolify_service" "test" {
  project_uuid     = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid      = "bbbb0001-0001-4000-8000-000000000001"
  destination_uuid = %q
  type             = "plausible"
  name             = "plausible-dest"
}
`, destUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_service.test", "destination_uuid", destUUID),
					resource.TestCheckResourceAttr("coolify_service.test", "uuid", state.uuid),
					func(_ *terraform.State) error {
						if gotBody == nil {
							return fmt.Errorf("create body not captured")
						}
						got, _ := gotBody["destination_uuid"].(string)
						if got != destUUID {
							return fmt.Errorf("POST destination_uuid = %v, want %q", gotBody["destination_uuid"], destUUID)
						}
						return nil
					},
				),
			},
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + fmt.Sprintf(`
resource "coolify_service" "test" {
  project_uuid     = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid      = "bbbb0001-0001-4000-8000-000000000001"
  destination_uuid = %q
  type             = "plausible"
  name             = "plausible-dest"
}
`, destUUID),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// TestServiceResource_CreateOmitsDestinationUUIDWhenUnset ensures we do not
// send destination_uuid when the attribute is omitted (omitempty / single-
// destination compatibility).
func TestServiceResource_CreateOmitsDestinationUUIDWhenUnset(t *testing.T) {
	t.Parallel()
	var gotBody map[string]interface{}
	state := &mockServiceState{
		uuid: "dddd0001-0001-4000-8000-000000000077",
		name: "plausible-omit",
	}
	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				http.Error(w, `{"error":"bad body"}`, http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": state.uuid})
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			if state.deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid": state.uuid, "name": state.name, "type": "plausible",
				"project_uuid":     "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":      "bbbb0001-0001-4000-8000-000000000001",
				"environment_name": "production",
			})
		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/services/%s", state.uuid):
			state.deleted = true
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/start") || strings.HasSuffix(r.URL.Path, "/stop")):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: serviceConfig(srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(_ *terraform.State) error {
						if gotBody == nil {
							return fmt.Errorf("create body not captured")
						}
						if _, ok := gotBody["destination_uuid"]; ok {
							return fmt.Errorf("expected destination_uuid omitted from POST, got %v", gotBody["destination_uuid"])
						}
						return nil
					},
				),
			},
		},
	})
}

func TestServiceResource_RedactAllEnvValuesInLogs(t *testing.T) {
	var mu sync.Mutex
	var postBody map[string]interface{}
	deleted := false

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services":
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"message":"bad json"}`, http.StatusBadRequest)
				return
			}
			mu.Lock()
			postBody = body
			deleted = false
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"uuid": "svc-redact-1"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/services/svc-redact-1":
			mu.Lock()
			gone := deleted
			mu.Unlock()
			if gone {
				http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":         "svc-redact-1",
				"name":         "redact-svc",
				"type":         "plausible",
				"project_uuid": "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":  "bbbb0001-0001-4000-8000-000000000001",
			})
		case r.Method == http.MethodDelete:
			mu.Lock()
			deleted = true
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})
		default:
			http.NotFound(w, r)
		}
	})

	t.Run("4.5.0 sends the field", func(t *testing.T) {
		postBody = nil
		srv := httptest.NewServer(acctest.WithVersionEndpointVersion(handler, "4.5.0"))
		defer srv.Close()
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
			Steps: []resource.TestStep{{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  name                         = "redact-svc"
  type                         = "plausible"
  project_uuid                 = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid                  = "bbbb0001-0001-4000-8000-000000000001"
  redact_all_env_values_in_logs = false
}
`,
				Check: func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					got, ok := postBody["redact_all_env_values_in_logs"].(bool)
					if !ok || got {
						return fmt.Errorf("POST redact_all_env_values_in_logs = %v, want false", postBody["redact_all_env_values_in_logs"])
					}
					return nil
				},
			}},
		})
	})

	t.Run("4.4.2 omits the field", func(t *testing.T) {
		postBody = nil
		srv := httptest.NewServer(acctest.WithVersionEndpointVersion(handler, "4.4.2"))
		defer srv.Close()
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
			Steps: []resource.TestStep{{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_service" "test" {
  name                         = "redact-svc"
  type                         = "plausible"
  project_uuid                 = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid                  = "bbbb0001-0001-4000-8000-000000000001"
  redact_all_env_values_in_logs = true
}
`,
				Check: func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if _, ok := postBody["redact_all_env_values_in_logs"]; ok {
						return fmt.Errorf("4.4.2 POST must omit redact_all_env_values_in_logs, got %v", postBody["redact_all_env_values_in_logs"])
					}
					return nil
				},
			}},
		})
	})
}

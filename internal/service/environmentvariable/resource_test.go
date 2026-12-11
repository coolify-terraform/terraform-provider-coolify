package environmentvariable_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_Create
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_Create(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-create-uuid",
		Key:       "DATABASE_URL",
		Value:     "postgres://localhost/mydb",
		IsPreview: false,
		IsBuild:   true,
	}

	mu := sync.Mutex{}
	deleted := false
	createBuildtimePresent := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "DATABASE_URL" || body["value"] != "postgres://localhost/mydb" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		_, createBuildtimePresent = body["is_buildtime"]
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkEnvVarDestroy(srv.URL, "applications", "cccc0001-0001-4000-8000-000000000001"),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "DATABASE_URL"
					value            = "postgres://localhost/mydb"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-create-uuid"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "key", "DATABASE_URL"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "postgres://localhost/mydb"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "true"),
					resource.TestCheckFunc(func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if createBuildtimePresent {
							return fmt.Errorf("expected create request to omit is_buildtime when is_build is omitted")
						}
						return nil
					}),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "DATABASE_URL"
					value            = "postgres://localhost/mydb"
				`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_Update
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_Update(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	currentEnvVar := client.EnvironmentVariable{
		UUID:      "env-update-uuid",
		Key:       "API_KEY",
		Value:     "initial-secret",
		IsPreview: false,
		IsBuild:   true,
	}
	updateBuildtimePresent := false
	updateBuildtimeValue := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": currentEnvVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{currentEnvVar})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if v, ok := body["value"].(string); ok {
			currentEnvVar.Value = v
		}
		if v, ok := body["is_buildtime"].(bool); ok {
			updateBuildtimePresent = true
			updateBuildtimeValue = v
			currentEnvVar.IsBuild = v
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != currentEnvVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "API_KEY"
					value            = "initial-secret"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "initial-secret"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "true"),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "API_KEY"
					value            = "updated-secret"
					is_build         = true
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "updated-secret"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "true"),
					resource.TestCheckFunc(func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if !updateBuildtimePresent {
							return fmt.Errorf("expected update request to include is_buildtime")
						}
						if !updateBuildtimeValue {
							return fmt.Errorf("expected update request to send is_buildtime=true")
						}
						return nil
					}),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ReadPreservesValueWhenAPIHidesIt
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ReadPreservesValueWhenAPIHidesIt(t *testing.T) {
	t.Parallel()
	currentEnvVar := client.EnvironmentVariable{
		UUID:      "env-hidden-uuid",
		Key:       "SECRET_KEY",
		Value:     "initial-secret",
		IsPreview: false,
		IsBuild:   true,
	}
	returnHiddenValue := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": currentEnvVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		resp := currentEnvVar
		if returnHiddenValue {
			resp.Value = ""
		}
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{resp})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if v, ok := body["value"].(string); ok {
			currentEnvVar.Value = v
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != currentEnvVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "SECRET_KEY"
					value            = "initial-secret"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "initial-secret"),
					resource.TestCheckFunc(func(s *terraform.State) error {
						returnHiddenValue = true
						return nil
					}),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "SECRET_KEY"
					value            = "initial-secret"
				`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestEnvironmentVariableResource_ReadMatchesExactUUIDEvenWithDuplicateKeys(t *testing.T) {
	t.Parallel()
	currentEnvVar := client.EnvironmentVariable{
		UUID:      "env-runtime-uuid",
		Key:       "SHARED_KEY",
		Value:     "runtime-secret",
		IsPreview: false,
		IsBuild:   true,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": currentEnvVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
			return
		}
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{
			{UUID: "env-preview-uuid", Key: "SHARED_KEY", Value: "preview-secret", IsPreview: true, IsBuild: true},
			currentEnvVar,
		})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != currentEnvVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkEnvVarDestroy(srv.URL, "applications", "cccc0001-0001-4000-8000-000000000001"),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "SHARED_KEY"
					value            = "runtime-secret"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-runtime-uuid"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "runtime-secret"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "false"),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "SHARED_KEY"
					value            = "runtime-secret"
				`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestEnvironmentVariableResource_Import(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:        "eeee0001-0001-4000-8000-000000000001",
		Key:         "IMPORT_VAR",
		Value:       "import-value",
		IsPreview:   false,
		IsBuild:     true,
		IsRuntime:   true,
		IsLiteral:   false,
		IsMultiline: false,
		Comment:     "",
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Step 1: create so the resource exists in state.
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "IMPORT_VAR"
					value            = "import-value"
				`),
			},
			// Step 2: import and verify.
			{
				ResourceName:                         "coolify_environment_variable.test",
				ImportState:                          true,
				ImportStateId:                        "application:cccc0001-0001-4000-8000-000000000001:eeee0001-0001-4000-8000-000000000001",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore:              []string{"value"},
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_CreateWithServiceUUID
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_CreateWithServiceUUID(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-svc-uuid",
		Key:       "REDIS_URL",
		Value:     "redis://localhost:6379",
		IsPreview: false,
		IsBuild:   false,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "REDIS_URL" || body["value"] != "redis://localhost:6379" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/services/{svcUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkEnvVarDestroy(srv.URL, "services", "ffff0001-0001-4000-8000-000000000001"),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "REDIS_URL"
					value        = "redis://localhost:6379"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-svc-uuid"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "key", "REDIS_URL"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "redis://localhost:6379"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "false"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ServiceUpdate
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ServiceUpdate(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	currentEnvVar := client.EnvironmentVariable{
		UUID: "env-svc-upd-uuid", Key: "LOG_LEVEL", Value: "info", IsPreview: false, IsBuild: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "LOG_LEVEL" || body["value"] != "info" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": currentEnvVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{currentEnvVar})
	})
	mux.HandleFunc("PATCH /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if v, ok := body["value"].(string); ok {
			currentEnvVar.Value = v
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/services/{svcUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != currentEnvVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "LOG_LEVEL"
					value        = "info"
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "info"),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "LOG_LEVEL"
					value        = "debug"
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "debug"),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ServiceBuildVarRejected
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ServiceBuildVarRejected(t *testing.T) {
	t.Parallel()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig("https://example.invalid", `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "LOG_LEVEL"
					value        = "debug"
					is_build     = true
				`),
				ExpectError: regexp.MustCompile("application-scoped environment variables"),
			},
		},
	})
}

func TestEnvironmentVariableResource_ServiceImport(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID: "eeee0002-0002-4000-8000-000000000001", Key: "SVC_VAR", Value: "svc-value", IsPreview: false, IsBuild: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "SVC_VAR" || body["value"] != "svc-value" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/services/{svcUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "SVC_VAR"
					value        = "svc-value"
				`),
			},
			{
				ResourceName:                         "coolify_environment_variable.test",
				ImportState:                          true,
				ImportStateId:                        "service:ffff0001-0001-4000-8000-000000000001:eeee0002-0002-4000-8000-000000000001",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore:              []string{"value"},
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ImportBadFormat
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ImportBadFormat(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": "env-err-uuid"})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{{UUID: "env-err-uuid", Key: "K", Value: "V"}})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "K"
					value            = "V"
				`),
			},
			{
				ResourceName:  "coolify_environment_variable.test",
				ImportState:   true,
				ImportStateId: "bad-format",
				ExpectError:   regexp.MustCompile(`Invalid import ID format`),
			},
		},
	})
}

func TestEnvironmentVariableResource_ImportBadType(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": "eeee0002-0002-4000-8000-000000000001"})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{{UUID: "eeee0002-0002-4000-8000-000000000001", Key: "K", Value: "V"}})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "K"
					value            = "V"
				`),
			},
			{
				ResourceName:  "coolify_environment_variable.test",
				ImportState:   true,
				ImportStateId: "unknown:aaaa0001-0001-4000-8000-000000000001:bbbb0001-0001-4000-8000-000000000001",
				ExpectError:   regexp.MustCompile(`Invalid import ID type`),
			},
		},
	})
}

func TestEnvironmentVariableResource_ImportBadParentUUID(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": "eeee0003-0003-4000-8000-000000000001"})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{{UUID: "eeee0003-0003-4000-8000-000000000001", Key: "K", Value: "V"}})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "K"
					value            = "V"
				`),
			},
			{
				ResourceName:  "coolify_environment_variable.test",
				ImportState:   true,
				ImportStateId: "application:not-a-uuid:eeee0003-0003-4000-8000-000000000001",
				ExpectError:   regexp.MustCompile(`(?s)Invalid Import ID.*parent UUID segment`),
			},
		},
	})
}

func TestEnvironmentVariableResource_ImportBadEnvUUID(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": "eeee0004-0004-4000-8000-000000000001"})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{{UUID: "eeee0004-0004-4000-8000-000000000001", Key: "K", Value: "V"}})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "K"
					value            = "V"
				`),
			},
			{
				ResourceName:  "coolify_environment_variable.test",
				ImportState:   true,
				ImportStateId: "application:aaaa0001-0001-4000-8000-000000000001:not-a-uuid",
				ExpectError:   regexp.MustCompile(`(?s)Invalid Import ID.*env variable UUID segment`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_Disappears
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_Disappears(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-disappear-uuid",
		Key:       "DISAPPEAR_VAR",
		Value:     "some-value",
		IsPreview: false,
		IsBuild:   true,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "DISAPPEAR_VAR"
					value            = "some-value"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_environment_variable.test", "uuid"),
					acctest.CheckResourceDisappears(srv.URL, "coolify_environment_variable.test", "/api/v1/applications/cccc0001-0001-4000-8000-000000000001/envs/"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ServiceDisappears
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ServiceDisappears(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID: "env-svc-disappear-uuid", Key: "SVC_GONE", Value: "val", IsPreview: false, IsBuild: false,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "SVC_GONE" || body["value"] != "val" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/services/{svcUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/services/{svcUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					service_uuid = "ffff0001-0001-4000-8000-000000000001"
					key          = "SVC_GONE"
					value        = "val"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_environment_variable.test", "uuid"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["coolify_environment_variable.test"]
						if !ok {
							return fmt.Errorf("resource not found in state")
						}
						uuid := rs.Primary.Attributes["uuid"]
						req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/services/ffff0001-0001-4000-8000-000000000001/envs/"+uuid, nil)
						resp, err := http.DefaultClient.Do(req)
						if err != nil {
							return err
						}
						resp.Body.Close()
						return nil
					},
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_InvalidKey
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_InvalidKey(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.NotFoundHandler()))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "1INVALID"
					value            = "test"
				`),
				ExpectError: regexp.MustCompile(`valid environment variable name`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_DatabaseDisappears
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_DatabaseDisappears(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID: "env-db-disappear-uuid", Key: "DB_GONE", Value: "val", IsPreview: false, IsBuild: false,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "DB_GONE" || body["value"] != "val" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/databases/{dbUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "DB_GONE"
					value         = "val"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_environment_variable.test", "uuid"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["coolify_environment_variable.test"]
						if !ok {
							return fmt.Errorf("resource not found in state")
						}
						uuid := rs.Primary.Attributes["uuid"]
						req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/databases/dddd0001-0001-4000-8000-000000000001/envs/"+uuid, nil)
						resp, err := http.DefaultClient.Do(req)
						if err != nil {
							return err
						}
						resp.Body.Close()
						return nil
					},
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_CreateDatabase
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_CreateDatabase(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-db-uuid",
		Key:       "POSTGRES_PASSWORD",
		Value:     "supersecret",
		IsPreview: false,
		IsBuild:   false,
	}

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "POSTGRES_PASSWORD" || body["value"] != "supersecret" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
		} else {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
		}
	})
	mux.HandleFunc("DELETE /api/v1/databases/{dbUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkEnvVarDestroy(srv.URL, "databases", "dddd0001-0001-4000-8000-000000000001"),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "POSTGRES_PASSWORD"
					value         = "supersecret"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-db-uuid"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "key", "POSTGRES_PASSWORD"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "supersecret"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "false"),
				),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_DatabaseUpdate
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_DatabaseUpdate(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	currentEnvVar := client.EnvironmentVariable{
		UUID: "env-db-upd-uuid", Key: "DB_MAX_CONN", Value: "10", IsPreview: false, IsBuild: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "DB_MAX_CONN" || body["value"] != "10" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": currentEnvVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{currentEnvVar})
	})
	mux.HandleFunc("PATCH /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if v, ok := body["value"].(string); ok {
			currentEnvVar.Value = v
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/databases/{dbUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != currentEnvVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "DB_MAX_CONN"
					value         = "10"
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "10"),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "DB_MAX_CONN"
					value         = "50"
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "50"),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_DatabaseImport
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_DatabaseBuildVarRejected(t *testing.T) {
	t.Parallel()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig("https://example.invalid", `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "DB_MAX_CONN"
					value         = "50"
					is_build      = true
				`),
				ExpectError: regexp.MustCompile("application-scoped environment variables"),
			},
		},
	})
}

func TestEnvironmentVariableResource_DatabaseImport(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID: "eeee0003-0003-4000-8000-000000000001", Key: "DB_VAR", Value: "db-value", IsPreview: false, IsBuild: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
			return
		}
		if body["key"] != "DB_VAR" || body["value"] != "db-value" {
			t.Errorf("POST body mismatch: got key=%v value=%v", body["key"], body["value"])
			http.Error(w, `{"error":"unexpected fields"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/databases/{dbUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/databases/{dbUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("dbUUID") != "dddd0001-0001-4000-8000-000000000001" || r.PathValue("envUUID") != envVar.UUID {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					database_uuid = "dddd0001-0001-4000-8000-000000000001"
					key           = "DB_VAR"
					value         = "db-value"
				`),
			},
			{
				ResourceName:                         "coolify_environment_variable.test",
				ImportState:                          true,
				ImportStateId:                        "database:dddd0001-0001-4000-8000-000000000001:eeee0003-0003-4000-8000-000000000001",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore:              []string{"value"},
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ReadParentNotFound
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ReadParentNotFound(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-readnf-uuid",
		Key:       "READNF_VAR",
		Value:     "readnf-value",
		IsPreview: false,
		IsBuild:   false,
	}

	var forceNotFound atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, _ *http.Request) {
		if forceNotFound.Load() {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "READNF_VAR"
					value            = "readnf-value"
				`),
				Check: resource.TestCheckResourceAttrSet("coolify_environment_variable.test", "uuid"),
			},
			{
				PreConfig: func() {
					forceNotFound.Store(true)
				},
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "READNF_VAR"
					value            = "readnf-value"
				`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ReadClientError
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ReadClientError(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:      "env-readerr-uuid",
		Key:       "READERR_VAR",
		Value:     "readerr-value",
		IsPreview: false,
		IsBuild:   false,
	}

	var forceReadError atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, _ *http.Request) {
		if forceReadError.Load() {
			http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "READERR_VAR"
					value            = "readerr-value"
				`),
				Check: resource.TestCheckResourceAttrSet("coolify_environment_variable.test", "uuid"),
			},
			{
				PreConfig: func() {
					forceReadError.Store(true)
				},
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "READERR_VAR"
					value            = "readerr-value"
				`),
				ExpectError: regexp.MustCompile(`Error reading environment variables`),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_CreateAPIError
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_CreateAPIError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"validation failed"}`, http.StatusUnprocessableEntity)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "550e8400-e29b-41d4-a716-446655440001"
					key              = "MY_VAR"
					value            = "test"
				`),
				ExpectError: regexp.MustCompile(`Error creating environment variable`),
			},
		},
	})
}

func TestEnvironmentVariableResource_CreateAdoptsExistingVariable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		status      int
		message     string
		wantPatches int
		expectError bool
		seedDiffers bool
	}{
		{
			name:        "reconciles seeded value and flags",
			status:      http.StatusConflict,
			message:     "Environment variable already exists. Use PATCH request to update it.",
			wantPatches: 1,
			seedDiffers: true,
		},
		{
			name:        "no-op when seeded variable matches",
			status:      http.StatusConflict,
			message:     "Environment variable already exists. Use PATCH request to update it.",
			wantPatches: 0,
		},
		{
			name:        "unrelated conflict still fails",
			status:      http.StatusConflict,
			message:     "Another resource conflicts.",
			expectError: true,
		},
		{
			name:        "API error still fails",
			status:      http.StatusUnprocessableEntity,
			message:     "validation failed",
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const parentUUID = "ffff0001-0001-4000-8000-000000000001"
			const envUUID = "eeee0001-0001-4000-8000-000000000001"
			mu := sync.Mutex{}
			row := client.EnvironmentVariable{
				UUID:        envUUID,
				Key:         "DATABASE_URL",
				Value:       "{{vault.database-url}}",
				IsShownOnce: true,
				IsLiteral:   true,
				IsMultiline: true,
				Comment:     "managed",
			}
			if tc.seedDiffers {
				row.Value = "old-value"
				row.IsShownOnce = false
				row.IsLiteral = false
				row.IsMultiline = false
				row.Comment = "seeded by compose"
			}
			posts, patches, lists := 0, 0, 0
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				mu.Lock()
				posts++
				mu.Unlock()
				http.Error(w, fmt.Sprintf(`{"message":%q}`, tc.message), tc.status)
			})
			mux.HandleFunc("GET /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				lists++
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode([]client.EnvironmentVariable{row})
			})
			mux.HandleFunc("PATCH /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Key         string  `json:"key"`
					Value       string  `json:"value"`
					IsLiteral   *bool   `json:"is_literal"`
					IsMultiline *bool   `json:"is_multiline"`
					IsShownOnce *bool   `json:"is_shown_once"`
					Comment     *string `json:"comment"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode PATCH body: %v", err)
					http.Error(w, "invalid body", http.StatusBadRequest)
					return
				}
				mu.Lock()
				defer mu.Unlock()
				if body.Key != row.Key {
					t.Errorf("PATCH key = %q, want %q", body.Key, row.Key)
				}
				patches++
				row.Value = body.Value
				if body.IsLiteral != nil {
					row.IsLiteral = *body.IsLiteral
				}
				if body.IsMultiline != nil {
					row.IsMultiline = *body.IsMultiline
				}
				if body.IsShownOnce != nil {
					row.IsShownOnce = *body.IsShownOnce
				}
				if body.Comment != nil {
					row.Comment = *body.Comment
				}
				w.WriteHeader(http.StatusOK)
			})
			mux.HandleFunc("DELETE /api/v1/services/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()

			config := testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
				service_uuid = %q
				key          = "DATABASE_URL"
				value        = "{{vault.database-url}}"
				is_literal   = true
				is_multiline = true
				is_shown_once = true
				comment      = "managed"
			`, parentUUID))
			firstStep := resource.TestStep{Config: config}
			if tc.expectError {
				firstStep.ExpectError = regexp.MustCompile(`Error creating environment variable`)
			} else {
				firstStep.Check = resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", envUUID),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "{{vault.database-url}}"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_literal", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_multiline", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_shown_once", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "comment", "managed"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if posts != 1 || patches != tc.wantPatches {
							return fmt.Errorf("posts=%d patches=%d, want 1/%d", posts, patches, tc.wantPatches)
						}
						if tc.wantPatches == 0 && row.Value != "{{vault.database-url}}" {
							return fmt.Errorf("seeded value changed unexpectedly: %q", row.Value)
						}
						return nil
					},
				)
			}
			steps := []resource.TestStep{firstStep}
			if !tc.expectError {
				steps = append(steps, resource.TestStep{
					Config:             config,
					PlanOnly:           true,
					ExpectNonEmptyPlan: false,
				})
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps:                    steps,
			})
			if !tc.expectError {
				mu.Lock()
				defer mu.Unlock()
				if lists < 1 {
					t.Errorf("GET list calls = %d, want at least one", lists)
				}
			}
		})
	}
}

func TestEnvironmentVariableResource_CreateAdoptsNullSeed(t *testing.T) {
	t.Parallel()
	const parentUUID = "ffff0001-0001-4000-8000-000000000001"
	const envUUID = "eeee0001-0001-4000-8000-000000000001"
	mu := sync.Mutex{}
	patched := false
	patches := 0
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Environment variable already exists. Use PATCH request to update it."}`, http.StatusConflict)
	})
	mux.HandleFunc("GET /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		already := patched
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if already {
			_, _ = w.Write([]byte(`[{"uuid":"` + envUUID + `","key":"DATABASE_URL","value":"{{vault.database-url}}","comment":"","is_preview":false}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"uuid":"` + envUUID + `","key":"DATABASE_URL","value":null,"comment":null,"is_preview":false}]`))
	})
	mux.HandleFunc("PATCH /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode PATCH body: %v", err)
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if body.Key != "DATABASE_URL" || body.Value != "{{vault.database-url}}" {
			t.Errorf("PATCH = %#v", body)
		}
		mu.Lock()
		patched = true
		patches++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	config := testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
		service_uuid = %q
		key          = "DATABASE_URL"
		value        = "{{vault.database-url}}"
	`, parentUUID))
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", envUUID),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "{{vault.database-url}}"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if patches != 1 {
							return fmt.Errorf("patches = %d, want 1", patches)
						}
						return nil
					},
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestEnvironmentVariableResource_CreateConflictWithoutMatchingRow(t *testing.T) {
	t.Parallel()
	const parentUUID = "ffff0001-0001-4000-8000-000000000001"
	cases := []struct {
		name string
		body string
	}{
		{name: "empty list", body: `[]`},
		{name: "preview row only", body: `[{"uuid":"eeee0001-0001-4000-8000-000000000001","key":"DATABASE_URL","value":"preview","is_preview":true}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := tc.body
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, `{"message":"Environment variable already exists. Use PATCH request to update it."}`, http.StatusConflict)
			})
			mux.HandleFunc("GET /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
			})
			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
						service_uuid = %q
						key          = "DATABASE_URL"
						value        = "managed"
					`, parentUUID)),
					ExpectError: regexp.MustCompile(`Error creating environment variable`),
				}},
			})
		})
	}
}

func TestEnvironmentVariableResource_CreateAdoptPatchFailure(t *testing.T) {
	t.Parallel()
	const parentUUID = "ffff0001-0001-4000-8000-000000000001"
	patches := 0
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Environment variable already exists. Use PATCH request to update it."}`, http.StatusConflict)
	})
	mux.HandleFunc("GET /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"uuid":"eeee0001-0001-4000-8000-000000000001","key":"DATABASE_URL","value":"seeded","is_preview":false}]`))
	})
	mux.HandleFunc("PATCH /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		patches++
		mu.Unlock()
		http.Error(w, `{"message":"patch failed"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
				service_uuid = %q
				key          = "DATABASE_URL"
				value        = "managed"
			`, parentUUID)),
			ExpectError: regexp.MustCompile(`Error reconciling existing environment variable`),
		}},
	})
	mu.Lock()
	defer mu.Unlock()
	if patches < 1 {
		t.Errorf("patches = %d, want at least 1", patches)
	}
}

func TestEnvironmentVariableResource_CreateAdoptsApplicationFlags(t *testing.T) {
	t.Parallel()
	const parentUUID = "aaaa0001-0001-4000-8000-000000000001"
	const envUUID = "bbbb0001-0001-4000-8000-000000000001"
	mu := sync.Mutex{}
	var patched map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Environment variable already exists. Use PATCH request to update it."}`, http.StatusConflict)
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		body := patched
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if body == nil {
			_, _ = w.Write([]byte(`[{"uuid":"` + envUUID + `","key":"TOKEN","value":"seeded","is_preview":false,"is_buildtime":true,"is_runtime":true,"compose_services":["api"]}]`))
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{body})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode PATCH body: %v", err)
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		body["uuid"] = envUUID
		mu.Lock()
		patched = body
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0"))
	defer srv.Close()
	config := testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
		application_uuid = %q
		key              = "TOKEN"
		value            = "managed"
		is_build         = false
		is_runtime       = true
		compose_services = ["web"]
	`, parentUUID))
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", envUUID),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "managed"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "compose_services.0", "web"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if patched == nil {
							return fmt.Errorf("expected a PATCH")
						}
						if patched["is_buildtime"] != false {
							return fmt.Errorf("is_buildtime = %v, want false", patched["is_buildtime"])
						}
						services, _ := patched["compose_services"].([]any)
						if len(services) != 1 || services[0] != "web" {
							return fmt.Errorf("compose_services = %#v, want [web]", patched["compose_services"])
						}
						return nil
					},
				),
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestEnvironmentVariableResource_ShownOnceFalseRejected(t *testing.T) {
	t.Parallel()
	cases := []struct {
		parent string
		attr   string
	}{
		{parent: "applications", attr: "application_uuid"},
		{parent: "services", attr: "service_uuid"},
		{parent: "databases", attr: "database_uuid"},
	}
	for _, tc := range cases {
		t.Run(tc.parent, func(t *testing.T) {
			t.Parallel()
			var patches atomic.Int32
			envVar := client.EnvironmentVariable{
				UUID: "env-lock-" + tc.parent, Key: "TOKEN", Value: "secret", IsShownOnce: true, IsBuild: true, IsRuntime: true,
			}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/"+tc.parent+"/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
			})
			mux.HandleFunc("GET /api/v1/"+tc.parent+"/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
			})
			mux.HandleFunc("PATCH /api/v1/"+tc.parent+"/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
				patches.Add(1)
				w.WriteHeader(http.StatusOK)
			})
			mux.HandleFunc("DELETE /api/v1/"+tc.parent+"/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()
			cfg := func(shown string) string {
				return testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
					%s = "aaaa0001-0001-4000-8000-000000000001"
					key           = "TOKEN"
					value         = "secret"
					is_shown_once = %s
				`, tc.attr, shown))
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: cfg("true"), Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_shown_once", "true")},
					{Config: cfg("false"), ExpectError: regexp.MustCompile(`stays locked`)},
				},
			})
			if patches.Load() != 0 {
				t.Fatalf("locked false sent %d patches", patches.Load())
			}
		})
	}
}

func TestEnvironmentVariableResource_ShownOnceFalseWhenUnset(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID: "env-lock-open", Key: "TOKEN", Value: "secret", IsShownOnce: false, IsBuild: true, IsRuntime: true,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["value"] != nil {
			envVar.Value = fmt.Sprint(body["value"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["is_shown_once"] == false {
			envVar.IsShownOnce = false
		}
		if body["value"] != nil {
			envVar.Value = fmt.Sprint(body["value"])
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "aaaa0001-0001-4000-8000-000000000001"
					key              = "TOKEN"
					value            = "secret"
					is_shown_once    = false
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_shown_once", "false"),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "aaaa0001-0001-4000-8000-000000000001"
					key              = "TOKEN"
					value            = "rotated"
					is_shown_once    = false
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "rotated"),
			},
		},
	})
}

func testEnvVarResourceConfig(endpoint, attrs string) string {
	return acctest.TestResourceConfig(endpoint, "coolify_environment_variable", "test", attrs)
}

func checkEnvVarDestroy(serverURL, parentType, parentUUID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "coolify_environment_variable" {
				continue
			}
			uuid := rs.Primary.Attributes["uuid"]
			if uuid == "" {
				continue
			}
			resp, err := http.Get(serverURL + "/api/v1/" + parentType + "/" + parentUUID + "/envs")
			if err != nil {
				return fmt.Errorf("checking env var destroy: %w", err)
			}
			defer resp.Body.Close()
			var envVars []client.EnvironmentVariable
			if err := json.NewDecoder(resp.Body).Decode(&envVars); err != nil {
				return fmt.Errorf("decoding env var list: %w", err)
			}
			for _, ev := range envVars {
				if ev.UUID == uuid {
					return fmt.Errorf("coolify_environment_variable %s still exists", uuid)
				}
			}
		}
		return nil
	}
}

// ---------------------------------------------------------------------------
// TestEnvironmentVariableResource_ApplicationExtendedFlags
// ---------------------------------------------------------------------------

func TestEnvironmentVariableResource_ApplicationExtendedFlags(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:        "env-ext-uuid",
		Key:         "BUILD_SECRET",
		Value:       "s3cret",
		IsPreview:   false,
		IsBuild:     true,
		IsRuntime:   false,
		IsLiteral:   true,
		IsMultiline: false,
		Comment:     "build only",
	}
	mu := sync.Mutex{}
	deleted := false
	var lastPOST map[string]interface{}
	var lastPATCH map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		lastPOST = body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if deleted {
			json.NewEncoder(w).Encode([]client.EnvironmentVariable{})
			return
		}
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{appUUID}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastPATCH = body
		if v, ok := body["comment"].(string); ok {
			envVar.Comment = v
		}
		if v, ok := body["is_runtime"].(bool); ok {
			envVar.IsRuntime = v
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{appUUID}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		deleted = true
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "BUILD_SECRET"
					value            = "s3cret"
					is_build         = true
					is_runtime       = false
					is_literal       = true
					comment          = "build only"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_runtime", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_literal", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_multiline", "false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "comment", "build only"),
					resource.TestCheckFunc(func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if lastPOST["is_buildtime"] != true {
							return fmt.Errorf("POST is_buildtime = %v, want true", lastPOST["is_buildtime"])
						}
						if lastPOST["is_runtime"] != false {
							return fmt.Errorf("POST is_runtime = %v, want false", lastPOST["is_runtime"])
						}
						if lastPOST["is_literal"] != true {
							return fmt.Errorf("POST is_literal = %v, want true", lastPOST["is_literal"])
						}
						if lastPOST["comment"] != "build only" {
							return fmt.Errorf("POST comment = %v", lastPOST["comment"])
						}
						return nil
					}),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "cccc0001-0001-4000-8000-000000000001"
					key              = "BUILD_SECRET"
					value            = "s3cret"
					is_build         = true
					is_runtime       = true
					is_literal       = true
					comment          = "now runtime too"
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_runtime", "true"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "comment", "now runtime too"),
					resource.TestCheckFunc(func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if lastPATCH["is_runtime"] != true {
							return fmt.Errorf("PATCH is_runtime = %v, want true", lastPATCH["is_runtime"])
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestEnvironmentVariableResource_ValidateConfig_RuntimeOnService(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testEnvVarResourceConfig(srv.URL, `
				service_uuid = "dddd0001-0001-4000-8000-000000000001"
				key          = "X"
				value        = "1"
				is_runtime   = true
			`),
			ExpectError: regexp.MustCompile(`only supported for application-scoped`),
		}},
	})
}

func TestEnvironmentVariableResource_PreviewTrueRejectedOutsideApplication(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		attr string
	}{
		{name: "service", attr: "service_uuid"},
		{name: "database", attr: "database_uuid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(acctest.WithVersionEndpoint(http.NewServeMux()))
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
						%s = "dddd0001-0001-4000-8000-000000000001"
						key        = "TOKEN"
						value      = "secret"
						is_preview = true
					`, tc.attr)),
					ExpectError: regexp.MustCompile(`only stored for application`),
				}},
			})
		})
	}
}

func TestEnvironmentVariableResource_PreviewChangeAdoptsTwin(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var posts, patches, deletes, conflicts int
	rows := []client.EnvironmentVariable{}
	findRow := func(key string, preview bool) int {
		for i, row := range rows {
			if row.Key == key && row.IsPreview == preview {
				return i
			}
		}
		return -1
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Key       string `json:"key"`
			Value     string `json:"value"`
			IsPreview *bool  `json:"is_preview"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.IsPreview == nil {
			http.Error(w, `{"message":"is_preview is required"}`, http.StatusBadRequest)
			return
		}
		preview := *body.IsPreview
		mu.Lock()
		defer mu.Unlock()
		if findRow(body.Key, preview) >= 0 {
			conflicts++
			http.Error(w, `{"message":"Environment variable already exists. Use PATCH request to update it."}`, http.StatusConflict)
			return
		}
		posts++
		id := fmt.Sprintf("env-%d-%t", posts, preview)
		rows = append(rows, client.EnvironmentVariable{
			UUID: id, Key: body.Key, Value: body.Value, IsPreview: preview, IsBuild: true, IsRuntime: true,
		})
		// Coolify copies a new non-preview application variable into a preview row.
		if !preview && findRow(body.Key, true) < 0 {
			rows = append(rows, client.EnvironmentVariable{
				UUID: "twin-" + id, Key: body.Key, Value: body.Value, IsPreview: true, IsBuild: true, IsRuntime: true,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"uuid": id})
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		current := append([]client.EnvironmentVariable(nil), rows...)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(current)
	})
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Key       string `json:"key"`
			Value     string `json:"value"`
			IsPreview *bool  `json:"is_preview"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.IsPreview == nil {
			http.Error(w, `{"message":"is_preview is required"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		idx := findRow(body.Key, *body.IsPreview)
		if idx < 0 {
			http.Error(w, `{"message":"Environment variable not found."}`, http.StatusNotFound)
			return
		}
		patches++
		rows[idx].Value = body.Value
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("envUUID")
		mu.Lock()
		defer mu.Unlock()
		next := make([]client.EnvironmentVariable, 0, len(rows))
		for _, row := range rows {
			if row.UUID == id {
				deletes++
				continue
			}
			next = append(next, row)
		}
		rows = next
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	app := `
		application_uuid = "aaaa0001-0001-4000-8000-000000000001"
		key              = "TOKEN"
		value            = "secret"
	`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, app+"is_preview = false\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-1-false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "false"),
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, app+"is_preview = true\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "twin-env-1-false"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_preview", "true"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if posts != 1 || patches != 1 || deletes != 1 || conflicts != 0 {
							return fmt.Errorf("posts=%d patches=%d deletes=%d conflicts=%d, want 1/1/1/0", posts, patches, deletes, conflicts)
						}
						if findRow("TOKEN", false) >= 0 {
							return fmt.Errorf("non-preview row still present")
						}
						return nil
					},
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, app+"is_preview = false\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-2-false"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if conflicts != 0 || posts != 2 {
							return fmt.Errorf("posts=%d conflicts=%d, want posts=2 conflicts=0", posts, conflicts)
						}
						return nil
					},
				),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, app+"is_preview = true\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "uuid", "env-3-true"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if conflicts != 0 || posts != 3 {
							return fmt.Errorf("posts=%d conflicts=%d, want posts=3 conflicts=0", posts, conflicts)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestEnvironmentVariableResource_ShownOnceOmittedKeepsStoredTrue(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:        "env-shown-locked",
		Key:         "TOKEN",
		Value:       "secret",
		IsBuild:     true,
		IsRuntime:   true,
		IsShownOnce: true,
	}
	var mu sync.Mutex
	var patches int
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["is_shown_once"] == false {
			t.Errorf("create sent is_shown_once=false while the stored value is true")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		patches++
		mu.Unlock()
		if body["is_shown_once"] == false {
			t.Errorf("update cleared a stored is_shown_once=true: %#v", body["is_shown_once"])
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	cfg := testEnvVarResourceConfig(srv.URL, `
		application_uuid = "aaaa0001-0001-4000-8000-000000000001"
		key              = "TOKEN"
		value            = "secret"
	`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if patches != 0 {
						return fmt.Errorf("create patched %d times", patches)
					}
					return nil
				},
			},
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_shown_once", "true"),
					func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if patches != 0 {
							return fmt.Errorf("omitted is_shown_once patched %d times", patches)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestEnvironmentVariableResource_ShownOnceSentOnServiceAndDatabase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		parent string
		attr   string
		uuid   string
	}{
		{parent: "services", attr: "service_uuid", uuid: "dddd0001-0001-4000-8000-000000000001"},
		{parent: "databases", attr: "database_uuid", uuid: "eeee0001-0001-4000-8000-000000000001"},
	}
	for _, tc := range cases {
		t.Run(tc.parent, func(t *testing.T) {
			t.Parallel()
			envVar := client.EnvironmentVariable{
				UUID:        "env-shown-" + tc.parent,
				Key:         "TOKEN",
				Value:       "secret",
				IsShownOnce: true,
			}
			mu := sync.Mutex{}
			var lastPOST map[string]interface{}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/"+tc.parent+"/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				lastPOST = body
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
			})
			mux.HandleFunc("GET /api/v1/"+tc.parent+"/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
			})
			mux.HandleFunc("DELETE /api/v1/"+tc.parent+"/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: testEnvVarResourceConfig(srv.URL, fmt.Sprintf(`
						%s = %q
						key           = "TOKEN"
						value         = "secret"
						is_shown_once = true
					`, tc.attr, tc.uuid)),
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_shown_once", "true"),
						func(_ *terraform.State) error {
							mu.Lock()
							defer mu.Unlock()
							if lastPOST["is_shown_once"] != true {
								return fmt.Errorf("POST is_shown_once = %v, want true", lastPOST["is_shown_once"])
							}
							if _, ok := lastPOST["is_buildtime"]; ok {
								return fmt.Errorf("%s POST must not send is_buildtime", tc.parent)
							}
							if _, ok := lastPOST["is_runtime"]; ok {
								return fmt.Errorf("%s POST must not send is_runtime", tc.parent)
							}
							return nil
						},
					),
				}},
			})
		})
	}
}

func TestEnvironmentVariableResource_ValidateConfig_RuntimeOnDatabase(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testEnvVarResourceConfig(srv.URL, `
				database_uuid = "eeee0001-0001-4000-8000-000000000001"
				key           = "X"
				value         = "1"
				is_runtime    = true
			`),
			ExpectError: regexp.MustCompile(`only supported for application-scoped`),
		}},
	})
}

func TestEnvironmentVariableResource_ServiceLiteralComment(t *testing.T) {
	t.Parallel()
	// Coolify model defaults is_buildtime/is_runtime to true even for services;
	// provider must not thrash state by reading those into app-only attrs.
	envVar := client.EnvironmentVariable{
		UUID:      "env-svc-lit",
		Key:       "FLAG",
		Value:     "1",
		IsBuild:   true,
		IsRuntime: true,
		IsLiteral: true,
		Comment:   "svc note",
	}
	mu := sync.Mutex{}
	var lastPOST map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastPOST = body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/services/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/services/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testEnvVarResourceConfig(srv.URL, `
				service_uuid = "dddd0001-0001-4000-8000-000000000001"
				key          = "FLAG"
				value        = "1"
				is_literal   = true
				comment      = "svc note"
			`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_literal", "true"),
				resource.TestCheckResourceAttr("coolify_environment_variable.test", "comment", "svc note"),
				resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_build", "false"),
				resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_runtime", "false"),
				resource.TestCheckFunc(func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if _, ok := lastPOST["is_buildtime"]; ok {
						return fmt.Errorf("service POST must not send is_buildtime")
					}
					if _, ok := lastPOST["is_runtime"]; ok {
						return fmt.Errorf("service POST must not send is_runtime")
					}
					if lastPOST["is_literal"] != true {
						return fmt.Errorf("is_literal = %v", lastPOST["is_literal"])
					}
					return nil
				}),
			),
		}},
	})
}

func TestEnvironmentVariableResource_ApplicationMultiline(t *testing.T) {
	t.Parallel()
	envVar := client.EnvironmentVariable{
		UUID:        "env-ml",
		Key:         "CERT",
		Value:       "line1\nline2",
		IsBuild:     true,
		IsRuntime:   true,
		IsMultiline: true,
	}
	mu := sync.Mutex{}
	var lastPOST map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastPOST = body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testEnvVarResourceConfig(srv.URL, `
				application_uuid = "aaaa0001-0001-4000-8000-000000000001"
				key              = "CERT"
				value            = "line1\nline2"
				is_multiline     = true
			`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_multiline", "true"),
				resource.TestCheckFunc(func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if lastPOST["is_multiline"] != true {
						return fmt.Errorf("POST is_multiline = %v, want true", lastPOST["is_multiline"])
					}
					return nil
				}),
			),
		}},
	})
}

func TestEnvironmentVariableResource_UpdateValueOnlyPreservesLiteral(t *testing.T) {
	t.Parallel()
	// Coolify application update uses is_literal ?? false; a value-only update
	// must still send is_literal so a true value is not cleared.
	envVar := client.EnvironmentVariable{
		UUID:      "env-lit-upd",
		Key:       "TOKEN",
		Value:     "v1",
		IsBuild:   true,
		IsRuntime: true,
		IsLiteral: true,
	}
	mu := sync.Mutex{}
	var lastPATCH map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if v, ok := body["value"].(string); ok {
			envVar.Value = v
		}
		if v, ok := body["is_literal"].(bool); ok {
			envVar.IsLiteral = v
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"uuid": envVar.UUID})
	})
	mux.HandleFunc("GET /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]client.EnvironmentVariable{envVar})
	})
	mux.HandleFunc("PATCH /api/v1/applications/{uuid}/envs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastPATCH = body
		mu.Unlock()
		if v, ok := body["value"].(string); ok {
			envVar.Value = v
		}
		if v, ok := body["is_literal"].(bool); ok {
			envVar.IsLiteral = v
		}
		if v, ok := body["is_multiline"].(bool); ok {
			envVar.IsMultiline = v
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/v1/applications/{uuid}/envs/{envUUID}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "aaaa0001-0001-4000-8000-000000000001"
					key              = "TOKEN"
					value            = "v1"
					is_literal       = true
				`),
				Check: resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_literal", "true"),
			},
			{
				Config: testEnvVarResourceConfig(srv.URL, `
					application_uuid = "aaaa0001-0001-4000-8000-000000000001"
					key              = "TOKEN"
					value            = "v2"
					is_literal       = true
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "value", "v2"),
					resource.TestCheckResourceAttr("coolify_environment_variable.test", "is_literal", "true"),
					resource.TestCheckFunc(func(_ *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if lastPATCH["is_literal"] != true {
							return fmt.Errorf("PATCH is_literal = %v, want true (must not omit)", lastPATCH["is_literal"])
						}
						if lastPATCH["is_multiline"] != false {
							return fmt.Errorf("PATCH is_multiline = %v, want false (must not omit)", lastPATCH["is_multiline"])
						}
						return nil
					}),
				),
			},
		},
	})
}

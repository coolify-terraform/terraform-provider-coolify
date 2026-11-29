package influxdb_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/dbtest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestInfluxdbDatabaseResource_CreateUpdateImport(t *testing.T) {
	t.Parallel()
	srv, _ := dbtest.NewMockServerVersion("influxdb", "influx-test-db", "influxdb:2.10-alpine", map[string]interface{}{
		"influxdb_admin_user":     "default",
		"influxdb_admin_password": "secret123",
	}, "4.8.0-rc.1")
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             acctest.CheckDestroy(srv.URL, "coolify_database_influxdb", "/api/v1/databases/"),
		Steps: []resource.TestStep{
			// Create
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "uuid", "aaaa0001-0001-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "name", "influx-test-db"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "image", "influxdb:2.10-alpine"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "is_public", "false"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "environment_name", "production"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "influxdb_admin_user", "default"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "status", "running"),
				),
			},
			// Plan idempotency
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			// Update
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
  name         = "updated-ch"
  description  = "Updated InfluxDB"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "name", "updated-ch"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "description", "Updated InfluxDB"),
				),
			},
			// Update limits (Coolify PATCH allow-list field)
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid  = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid   = "bbbb0001-0001-4000-8000-000000000001"
  name          = "updated-ch"
  description   = "Updated InfluxDB"
  limits_memory = "512M"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "limits_memory", "512M"),
				),
			},
			// Update health check fields to non-default values
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid            = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid             = "bbbb0001-0001-4000-8000-000000000001"
  name                    = "updated-ch"
  description             = "Updated InfluxDB"
  health_check_enabled    = false
  health_check_interval   = 30
  health_check_timeout    = 10
  health_check_retries    = 3
  health_check_start_period = 15
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "health_check_enabled", "false"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "health_check_interval", "30"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "health_check_timeout", "10"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "health_check_retries", "3"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "health_check_start_period", "15"),
				),
			},
			// Import
			{
				ResourceName:      "coolify_database_influxdb.test",
				ImportState:       true,
				ImportStateId:     "aaaa0001-0001-4000-8000-000000000001",
				ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore: []string{"influxdb_admin_password"},
			},
		},
	})
}

func TestInfluxdbDatabaseResource_CreateWithLimitsMemory(t *testing.T) {
	t.Parallel()
	srv, state := dbtest.NewMockServerVersion("influxdb", "ch-ts-db", "influxdb:2.10-alpine", map[string]interface{}{
		"influxdb_admin_user":     "default",
		"influxdb_admin_password": "secret123",
	}, "4.8.0-rc.1")
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid  = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid   = "bbbb0001-0001-4000-8000-000000000001"
  limits_memory = "512M"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "limits_memory", "512M"),
					func(_ *terraform.State) error {
						if v, ok := state.LastCreate["limits_memory"]; !ok || v != "512M" {
							return fmt.Errorf("create POST limits_memory = %v, want 512M", state.LastCreate["limits_memory"])
						}
						for _, k := range []string{"is_log_drain_enabled", "is_include_timestamps", "enable_ssl", "ssl_mode"} {
							if _, ok := state.LastCreate[k]; ok {
								return fmt.Errorf("create POST sent unallowed key %s", k)
							}
							if _, ok := state.LastPatch[k]; ok {
								return fmt.Errorf("create PATCH sent unallowed key %s", k)
							}
						}
						return nil
					},
				),
			},
		},
	})
}

func TestInfluxdbDatabaseResource_CreateWithCredentials(t *testing.T) {
	t.Parallel()
	var capturedBody map[string]interface{}
	mu := sync.Mutex{}
	deleted := false
	chUUID := "ch-creds-uuid-001"

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/databases/influxdb":
			if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
				http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": chUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", chUUID):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":                      chUUID,
				"name":                      "ch-creds-db",
				"project_uuid":              "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":               "bbbb0001-0001-4000-8000-000000000001",
				"environment_name":          "production",
				"image":                     "influxdb:2.10-alpine",
				"is_public":                 false,
				"influxdb_admin_user":       "myadmin",
				"influxdb_admin_password":   "mypass123",
				"limits_memory":             "0",
				"limits_memory_swap":        "0",
				"limits_memory_swappiness":  60,
				"limits_memory_reservation": "0",
				"limits_cpus":               "0",
				"limits_cpuset":             "0",
				"limits_cpu_shares":         1024,
				"health_check_enabled":      true,
				"health_check_interval":     15,
				"health_check_timeout":      5,
				"health_check_retries":      5,
				"health_check_start_period": 5,
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", chUUID):
			deleted = true
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}), "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid              = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid               = "bbbb0001-0001-4000-8000-000000000001"
  influxdb_admin_user     = "myadmin"
  influxdb_admin_password = "mypass123"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "influxdb_admin_user", "myadmin"),
					func(s *terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if capturedBody == nil {
							return fmt.Errorf("Create request body was not captured")
						}
						if v, ok := capturedBody["influxdb_admin_user"].(string); !ok || v != "myadmin" {
							return fmt.Errorf("expected influxdb_admin_user=myadmin in Create body, got %v", capturedBody["influxdb_admin_user"])
						}
						if v, ok := capturedBody["influxdb_admin_password"].(string); !ok || v != "mypass123" {
							return fmt.Errorf("expected influxdb_admin_password=mypass123 in Create body, got %v", capturedBody["influxdb_admin_password"])
						}
						return nil
					},
				),
			},
		},
	})
}

func TestInfluxdbDatabaseResource_CreateReadBackFailurePreservesState(t *testing.T) {
	t.Parallel()
	const influxdbUUID = "aaaa0009-0009-4000-8000-000000000009"

	var forceReadFailure atomic.Bool
	var deleted atomic.Bool
	var posts atomic.Int32
	var deletes atomic.Int32

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/databases/influxdb":
			var body struct {
				ProjectUUID string `json:"project_uuid"`
				ServerUUID  string `json:"server_uuid"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
				return
			}
			if body.ProjectUUID != "aaaa0001-0001-4000-8000-000000000001" || body.ServerUUID != "bbbb0001-0001-4000-8000-000000000001" {
				http.Error(w, `{"error":"unexpected identity"}`, http.StatusUnprocessableEntity)
				return
			}
			// Arm only the first create. Retries must keep failing, and the
			// tainted replace must be readable. Clear deleted so that replace
			// is not a 404 left over from destroy. Delete polls until GET is
			// not found.
			if posts.Add(1) == 1 {
				forceReadFailure.Store(true)
			}
			deleted.Store(false)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"uuid": influxdbUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", influxdbUUID):
			if deleted.Load() {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			if forceReadFailure.Load() {
				http.Error(w, `{"error":"boom"}`, http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":                      influxdbUUID,
				"name":                      "ch-readback-db",
				"description":               "",
				"project_uuid":              "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":               "bbbb0001-0001-4000-8000-000000000001",
				"environment_name":          "production",
				"image":                     "influxdb:2.10-alpine",
				"is_public":                 false,
				"public_port":               nil,
				"influxdb_admin_user":       "default",
				"influxdb_admin_password":   "secret123",
				"limits_memory":             "0",
				"limits_memory_swap":        "0",
				"limits_memory_swappiness":  60,
				"limits_memory_reservation": "0",
				"limits_cpus":               "0",
				"limits_cpuset":             "0",
				"limits_cpu_shares":         1024,
				"status":                    "running",
				"internal_db_url":           "",
			})

		case r.Method == http.MethodPatch && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", influxdbUUID):
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "updated"})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", influxdbUUID):
			deletes.Add(1)
			deleted.Store(true)
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}), "4.8.0-rc.1"))
	defer srv.Close()

	config := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`(?s)InfluxDB database created but refresh failed.*Could not read InfluxDB database.*partial Terraform state was saved`),
			},
			{
				PreConfig: func() { forceReadFailure.Store(false) },
				Config:    config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "name", "ch-readback-db"),
					resource.TestCheckResourceAttr("coolify_database_influxdb.test", "image", "influxdb:2.10-alpine"),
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

func TestInfluxdbDatabaseResource_CreateAPIError(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/databases/influxdb", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"validation failed: server not reachable"}`, http.StatusUnprocessableEntity)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}`,
				ExpectError: regexp.MustCompile(`Error creating InfluxDB database`),
			},
		},
	})
}

func TestInfluxdbDatabaseResource_Disappears(t *testing.T) {
	t.Parallel()
	mu := sync.Mutex{}
	deleted := false
	chUUID := "ch-disappear-uuid-001"

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/databases/influxdb":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"uuid": chUUID})

		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", chUUID):
			if deleted {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uuid":                      chUUID,
				"name":                      "disappearing-ch",
				"project_uuid":              "aaaa0001-0001-4000-8000-000000000001",
				"server_uuid":               "bbbb0001-0001-4000-8000-000000000001",
				"environment_name":          "production",
				"image":                     "influxdb:2.10-alpine",
				"is_public":                 false,
				"influxdb_admin_user":       "default",
				"influxdb_admin_password":   "secret",
				"limits_memory":             "0",
				"limits_memory_swap":        "0",
				"limits_memory_swappiness":  60,
				"limits_memory_reservation": "0",
				"limits_cpus":               "0",
				"limits_cpuset":             "0",
				"limits_cpu_shares":         1024,
				"health_check_enabled":      true,
				"health_check_interval":     15,
				"health_check_timeout":      5,
				"health_check_retries":      5,
				"health_check_start_period": 5,
			})

		case r.Method == http.MethodDelete && r.URL.Path == fmt.Sprintf("/api/v1/databases/%s", chUUID):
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
	}), "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_database_influxdb" "test" {
  project_uuid = "aaaa0001-0001-4000-8000-000000000001"
  server_uuid  = "bbbb0001-0001-4000-8000-000000000001"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_database_influxdb.test", "uuid"),
					acctest.CheckResourceDisappears(srv.URL, "coolify_database_influxdb.test", "/api/v1/databases/"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

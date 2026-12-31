package deployment_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/deployment"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestMain(m *testing.M) {
	deployment.SetPollIntervalForTest(100 * time.Millisecond)
	os.Exit(m.Run())
}

func requireDeployQueryUUID(w http.ResponseWriter, r *http.Request, expectedAppUUID string) bool {
	if r.URL.Query().Get("uuid") == expectedAppUUID {
		return true
	}

	http.Error(w, `{"message":"No resources found."}`, http.StatusNotFound)
	return false
}

func writeDeployQueued(w http.ResponseWriter, appUUID, deploymentUUID string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"deployments": []map[string]string{{
			"message":         "Application deployment queued.",
			"resource_uuid":   appUUID,
			"deployment_uuid": deploymentUUID,
		}},
	})
}

// writeDeploySkipped returns Coolify's skip body: HTTP 200 with no
// deployment_uuid. queue_application_deployment returns skipped when the
// same commit is already queued or in_progress.
func writeDeploySkipped(w http.ResponseWriter, appUUID string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"deployments": []map[string]string{{
			"message":       "Deployment already queued for this commit.",
			"resource_uuid": appUUID,
		}},
	})
}

func TestDeploymentResource_Create(t *testing.T) {
	t.Parallel()
	deploymentUUID := "aaaa0001-0001-4000-8000-000000000001"
	appUUID := "cccc0002-0002-4000-8000-000000000002"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": uuid,
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "application_uuid", appUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "status", "queued"),
					resource.TestCheckResourceAttr("coolify_deployment.test", "triggers.version", "1"),
				),
			},
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestDeploymentResource_CancelPrevious(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0002-0002-4000-8000-000000000002"
	deploymentUUID := "aaaa0001-0001-4000-8000-000000000099"
	var got string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("cancel_previous")
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  cancel_previous  = "queued"
}
`, srv.URL, appUUID),
			Check: resource.TestCheckResourceAttr("coolify_deployment.test", "cancel_previous", "queued"),
		}},
	})
	if got != "queued" {
		t.Fatalf("cancel_previous = %q", got)
	}
}

func TestDeploymentResource_TriggersForceNew(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0001-0001-4000-8000-000000000001"
	mu := sync.Mutex{}
	deploymentCount := 0

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		mu.Lock()
		deploymentCount++
		uuid := fmt.Sprintf("dep-uuid-%d", deploymentCount)
		mu.Unlock()
		writeDeployQueued(w, appUUID, uuid)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": uuid,
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", "dep-uuid-1"),
					resource.TestCheckResourceAttr("coolify_deployment.test", "triggers.version", "1"),
				),
			},
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "2"
  }
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", "dep-uuid-2"),
					resource.TestCheckResourceAttr("coolify_deployment.test", "triggers.version", "2"),
				),
			},
		},
	})
}

func TestDeploymentResource_Import(t *testing.T) {
	t.Parallel()
	deploymentUUID := "bbbb0001-0001-4000-8000-000000000001"
	appUUID := "cccc0001-0001-4000-8000-000000000001"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": uuid,
			"status":          "finished",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
			},
			{
				ResourceName:                         "coolify_deployment.test",
				ImportState:                          true,
				ImportStateId:                        appUUID + ":" + deploymentUUID,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateVerifyIgnore:              []string{"triggers", "wait_for_completion", "status"},
			},
		},
	})
}

func TestDeploymentResource_Disappears(t *testing.T) {
	t.Parallel()
	testDeploymentMissingRowKeeps(t, "queued", "dep-disappear-uuid")
}

func TestDeploymentResource_MissingRowKeepsStatus(t *testing.T) {
	t.Parallel()
	// finished, failed, and in_progress are the statuses Create actually
	// stores. error, cancelled-by-user, and skipped are included so a
	// later allow-list in Read fails this test.
	for _, status := range []string{"finished", "failed", "in_progress", "error", "cancelled-by-user", "skipped"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			testDeploymentMissingRowKeeps(t, status, "dep-keep-"+status)
		})
	}
}

// testDeploymentMissingRowKeeps creates a deployment, then makes every
// later GET 404. The post-apply refresh plan must be a no-op that still
// shows the created uuid and the status stored before the row disappeared.
func testDeploymentMissingRowKeeps(t *testing.T, status, deploymentUUID string) {
	t.Helper()
	appUUID := "cccc0001-0001-4000-8000-000000000001"

	mu := sync.Mutex{}
	deleted := false

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if deleted {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		uuid := r.PathValue("uuid")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": uuid,
			"status":          status,
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "status", status),
					func(*terraform.State) error {
						mu.Lock()
						deleted = true
						mu.Unlock()
						return nil
					},
				),
				ExpectNonEmptyPlan: false,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_deployment.test", plancheck.ResourceActionNoop),
						plancheck.ExpectKnownValue("coolify_deployment.test", tfjsonpath.New("uuid"), knownvalue.StringExact(deploymentUUID)),
						plancheck.ExpectKnownValue("coolify_deployment.test", tfjsonpath.New("status"), knownvalue.StringExact(status)),
					},
				},
			},
		},
	})
}

func TestDeploymentResource_ImportMissingDoesNotDeploy(t *testing.T) {
	t.Parallel()
	// Import of a missing UUID must not POST. The next apply updates in
	// place when neither triggers nor cancel_previous is set, and replaces
	// (one POST) when either is set.
	cases := []struct {
		name       string
		extra      string
		version    string
		wantAction plancheck.ResourceActionType
		wantPosts  int32
	}{
		{name: "defaults", wantAction: plancheck.ResourceActionUpdate},
		{name: "triggers", extra: "triggers = {\n    branch = \"main\"\n  }", wantAction: plancheck.ResourceActionReplace, wantPosts: 1},
		{name: "cancel_previous", extra: "cancel_previous = \"queued\"", version: "4.7.1", wantAction: plancheck.ResourceActionReplace, wantPosts: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testDeploymentImportMissing(t, tc.extra, tc.version, tc.wantAction, tc.wantPosts)
		})
	}
}

func testDeploymentImportMissing(t *testing.T, extra, version string, wantAction plancheck.ResourceActionType, wantPosts int32) {
	t.Helper()
	appUUID := "cccc0001-0001-4000-8000-000000000001"
	importedUUID := "bbbb0001-0001-4000-8000-000000000001"
	createdUUID := "bbbb0002-0002-4000-8000-000000000002"
	var posts atomic.Int32
	var cancels atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		posts.Add(1)
		writeDeployQueued(w, appUUID, createdUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, _ *http.Request) {
		cancels.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	handler := http.Handler(mux)
	if version != "" {
		handler = acctest.WithVersionEndpointVersion(mux, version)
	} else {
		handler = acctest.WithVersionEndpoint(mux)
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()

	body := "application_uuid = " + fmt.Sprintf("%q", appUUID)
	if extra != "" {
		body += "\n  " + extra
	}
	cfg := fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  %s
}
`, srv.URL, body)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:             cfg,
				ResourceName:       "coolify_deployment.test",
				ImportState:        true,
				ImportStateId:      appUUID + ":" + importedUUID,
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if posts.Load() != 0 {
						return fmt.Errorf("import POSTed deploy %d times", posts.Load())
					}
					if len(states) != 1 {
						return fmt.Errorf("imported states = %d", len(states))
					}
					got := states[0].Attributes
					if got["application_uuid"] != appUUID {
						return fmt.Errorf("application_uuid = %q", got["application_uuid"])
					}
					if got["uuid"] != importedUUID {
						return fmt.Errorf("uuid = %q", got["uuid"])
					}
					if got["status"] != "" {
						return fmt.Errorf("status = %q, want unset", got["status"])
					}
					return nil
				},
			},
			{
				Config:             cfg,
				ExpectNonEmptyPlan: false,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_deployment.test", wantAction),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						if posts.Load() != wantPosts {
							return fmt.Errorf("deploy POSTs = %d, want %d", posts.Load(), wantPosts)
						}
						if cancels.Load() != 0 {
							return fmt.Errorf("cancel calls = %d, want 0", cancels.Load())
						}
						return nil
					},
				),
			},
		},
	})
	if posts.Load() != wantPosts {
		t.Fatalf("deploy POSTs = %d, want %d", posts.Load(), wantPosts)
	}
	if cancels.Load() != 0 {
		t.Fatalf("cancel calls = %d, want 0", cancels.Load())
	}
}

func TestDeploymentResource_ReplaceWhileMissingPosts(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0001-0001-4000-8000-000000000001"
	firstUUID := "dddd0001-0001-4000-8000-000000000001"
	secondUUID := "dddd0002-0002-4000-8000-000000000002"
	var posts atomic.Int32
	var cancels atomic.Int32
	var missingOld atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		n := posts.Add(1)
		uuid := firstUUID
		if n > 1 {
			uuid = secondUUID
		}
		writeDeployQueued(w, appUUID, uuid)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if missingOld.Load() && r.PathValue("uuid") == firstUUID {
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		// finished so the test harness destroy of the replacement does not
		// cancel. The missing row is the first UUID, and that GET is 404.
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "finished",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, _ *http.Request) {
		cancels.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	config := func(version string) string {
		return fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = %q
  }
}
`, srv.URL, appUUID, version)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("1"),
				Check:  resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", firstUUID),
			},
			{
				PreConfig: func() { missingOld.Store(true) },
				Config:    config("2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_deployment.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", secondUUID),
			},
		},
	})
	if posts.Load() != 2 {
		t.Fatalf("deploy POSTs = %d, want 2", posts.Load())
	}
	if cancels.Load() != 0 {
		t.Fatalf("cancel calls = %d, want 0", cancels.Load())
	}
}

func TestDeploymentResource_DeleteWhileMissing(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0001-0001-4000-8000-000000000001"
	deploymentUUID := "eeee0001-0001-4000-8000-000000000001"
	var posts atomic.Int32
	var cancels atomic.Int32
	var missingGets atomic.Int32
	var missing atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		posts.Add(1)
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if missing.Load() {
			missingGets.Add(1)
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, _ *http.Request) {
		cancels.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
			},
			{
				PreConfig: func() { missing.Store(true) },
				Config:    acctest.ProviderBlockForURL(srv.URL),
			},
		},
	})
	if posts.Load() != 1 {
		t.Fatalf("deploy POSTs = %d, want 1", posts.Load())
	}
	if cancels.Load() != 0 {
		t.Fatalf("cancel calls = %d, want 0", cancels.Load())
	}
	// Refresh keeps the object, then Delete GETs the missing row. One GET
	// would mean RemoveResource dropped it before destroy.
	if missingGets.Load() < 2 {
		t.Fatalf("missing-row GETs = %d, want at least 2 (refresh and delete)", missingGets.Load())
	}
}

func TestDeploymentResource_ReadServerError(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0001-0001-4000-8000-000000000001"
	deploymentUUID := "ffff0001-0001-4000-8000-000000000001"
	var failReads atomic.Bool
	var failedGets atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		// One 500 followed by 200 is retried (RetryMax 3) and Read would
		// store the later status. The refresh GET and its retries all
		// return 500. A later GET (test-harness destroy) is 404 so destroy
		// still succeeds.
		if failReads.Load() {
			n := failedGets.Add(1)
			if n <= 4 {
				http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
				return
			}
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "finished",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	cfg := fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check:  resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
			},
			{
				PreConfig:   func() { failReads.Store(true) },
				Config:      cfg,
				ExpectError: regexp.MustCompile(`Error reading deployment`),
			},
		},
	})
	// Initial GET plus RetryMax 3. A single 500 would not reach this count.
	if failedGets.Load() < 4 {
		t.Fatalf("failed GETs = %d, want at least 4", failedGets.Load())
	}
}

func TestDeploymentResource_CreateReadBackFailureDefaultsQueued(t *testing.T) {
	t.Parallel()
	deploymentUUID := "readback-fail-0001-4000-8000-000000000001"
	appUUID := "cccc0003-0003-4000-8000-000000000003"
	var readBackCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != appUUID {
			http.Error(w, `{"message":"Application not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"count": 0, "deployments": []any{}})
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		count := readBackCalls.Add(1)
		// Fail resolve GET (4 attempts) plus Create status read-back
		// (4 more) so the "default to queued" fallback still runs.
		// Succeed afterward so the post-apply refresh Read works.
		if count <= 8 {
			http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	config := fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "status", "queued"),
					resource.TestCheckResourceAttr("coolify_deployment.test", "triggers.version", "1"),
				),
			},
			{
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestDeploymentResource_WaitForCompletion(t *testing.T) {
	t.Parallel()
	deploymentUUID := "wait-0001-0001-4000-8000-000000000001"
	appUUID := "cccc0003-0003-4000-8000-000000000003"

	mu := sync.Mutex{}
	getCount := 0

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		getCount++
		n := getCount
		mu.Unlock()
		uuid := r.PathValue("uuid")
		status := "in_progress"
		if n >= 3 {
			status = "finished"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": uuid,
			"status":          status,
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", deploymentUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "status", "finished"),
					resource.TestCheckResourceAttr("coolify_deployment.test", "wait_for_completion", "true"),
				),
			},
		},
	})
}

func TestDeploymentResource_WaitForCompletionFailed(t *testing.T) {
	t.Parallel()

	for _, failureStatus := range []string{"failed", "error"} {
		t.Run(failureStatus, func(t *testing.T) {
			t.Parallel()
			deploymentUUID := "wait-err-0001-4000-8000-000000000001"
			appUUID := "cccc0004-0004-4000-8000-000000000004"

			mu := sync.Mutex{}
			getCount := 0

			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
				if !requireDeployQueryUUID(w, r, appUUID) {
					return
				}
				writeDeployQueued(w, appUUID, deploymentUUID)
			})
			mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				getCount++
				n := getCount
				mu.Unlock()
				uuid := r.PathValue("uuid")
				// Coolify uses ApplicationDeploymentStatus::FAILED ("failed")
				// for deployment failures. The provider also handles "error"
				// (ProcessStatus) for safety. This test exercises both.
				status := "in_progress"
				if n >= 3 {
					status = failureStatus
				}
				w.Header().Set("Content-Type", "application/json")
				body := map[string]interface{}{
					"deployment_uuid": uuid,
					"status":          status,
				}
				if status == failureStatus {
					body["logs"] = []map[string]interface{}{
						{"output": "git clone https://x-access-token:ghp_leakedtoken@github.com/org/repo.git", "hidden": false},
						{"output": "docker login -u user -p s3cret", "hidden": false},
					}
				}
				json.NewEncoder(w).Encode(body)
			})

			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				ErrorCheck: func(err error) error {
					msg := err.Error()
					if strings.Contains(msg, "ghp_") || strings.Contains(msg, "docker login") {
						return fmt.Errorf("deployment failed diagnostic leaked raw logs")
					}
					return err
				},
				Steps: []resource.TestStep{
					{
						Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
						ExpectError: regexp.MustCompile(fmt.Sprintf(
							`(?s)Deployment %s ended with status\s+'%s'\.\s+Check the Coolify UI \(application > Deployments\)`,
							regexp.QuoteMeta(deploymentUUID), failureStatus,
						)),
					},
				},
			})
		})
	}
}

func TestDeploymentResource_WaitStopsWhenCoolifyStops(t *testing.T) {
	t.Parallel()

	for _, finalStatus := range []string{"cancelled-by-user", "skipped"} {
		t.Run(finalStatus, func(t *testing.T) {
			t.Parallel()
			deploymentUUID := "wait-stop-0001-4000-8000-000000000001"
			appUUID := "cccc0021-0021-4000-8000-000000000021"

			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
				if !requireDeployQueryUUID(w, r, appUUID) {
					return
				}
				writeDeployQueued(w, appUUID, deploymentUUID)
			})
			mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{
					"deployment_uuid": r.PathValue("uuid"),
					"status":          finalStatus,
				})
			})

			srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
			defer srv.Close()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{
						Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  timeouts = {
    create = "2s"
  }
}
`, srv.URL, appUUID),
						ExpectError: regexp.MustCompile(fmt.Sprintf(
							`(?s)Deployment %s ended with status\s+'%s'`,
							regexp.QuoteMeta(deploymentUUID), finalStatus,
						)),
					},
				},
			})
		})
	}
}

func TestDeploymentResource_WaitForCompletionTimeout(t *testing.T) {
	t.Parallel()
	deploymentUUID := "wait-timeout-0001-4000-8000-000000000001"
	appUUID := "cccc0005-0005-4000-8000-000000000005"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "in_progress",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  timeouts = {
    create = "1s"
  }
}
`, srv.URL, appUUID),
				ExpectError: regexp.MustCompile(`Deployment timed out`),
			},
		},
	})
}

func TestDeploymentResource_ImportBadFormat(t *testing.T) {
	t.Parallel()
	deploymentUUID := "bbbb0002-0002-4000-8000-000000000002"
	appUUID := "cccc0002-0002-4000-8000-000000000002"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			{
				ResourceName:  "coolify_deployment.test",
				ImportState:   true,
				ImportStateId: "just-a-single-uuid",
				ExpectError:   regexp.MustCompile(`Invalid import ID format`),
			},
		},
	})
}

func TestDeploymentResource_ImportBadUUID(t *testing.T) {
	t.Parallel()
	deploymentUUID := "bbbb0003-0003-4000-8000-000000000003"
	appUUID := "cccc0003-0003-4000-8000-000000000003"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			{
				ResourceName:  "coolify_deployment.test",
				ImportState:   true,
				ImportStateId: "not-valid:also-not-valid",
				ExpectError:   regexp.MustCompile(`Invalid Import ID`),
			},
		},
	})
}

func TestDeploymentResource_ImportBadDeploymentUUID(t *testing.T) {
	t.Parallel()
	deploymentUUID := "bbbb0004-0004-4000-8000-000000000004"
	appUUID := "cccc0004-0004-4000-8000-000000000004"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			{
				ResourceName:  "coolify_deployment.test",
				ImportState:   true,
				ImportStateId: appUUID + ":not-a-uuid",
				ExpectError:   regexp.MustCompile(`(?s)Invalid Import ID.*deployment UUID segment`),
			},
		},
	})
}

func TestDeploymentResource_UpdateWaitForCompletion(t *testing.T) {
	t.Parallel()
	deploymentUUID := "aaaa0006-0006-4000-8000-000000000006"
	appUUID := "cccc0006-0006-4000-8000-000000000006"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "finished",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Create with wait_for_completion = false (default)
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				Check: resource.TestCheckResourceAttr("coolify_deployment.test", "wait_for_completion", "false"),
			},
			// Update wait_for_completion without changing triggers (should not error)
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				Check: resource.TestCheckResourceAttr("coolify_deployment.test", "wait_for_completion", "true"),
			},
			// Idempotency
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid    = %q
  wait_for_completion = true
  triggers = {
    version = "1"
  }
}
`, srv.URL, appUUID),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestDeploymentResource_EmptyUUID(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0007-0007-4000-8000-000000000007"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeploySkipped(w, appUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != appUUID {
			http.Error(w, `{"message":"Application not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"count": 0, "deployments": []any{}})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				ExpectError: regexp.MustCompile("Deployment triggered but no UUID returned"),
			},
		},
	})
}

func TestDeploymentResource_InvalidUUID(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.NotFoundHandler()))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = "not-a-valid-uuid"
}
`, srv.URL),
				ExpectError: acctest.UUIDValidationError(),
			},
		},
	})
}

// ---------------------------------------------------------------------------
// TestDeploymentResource_CreateAPIError
// ---------------------------------------------------------------------------

func TestDeploymentResource_DestroyCancelsQueued(t *testing.T) {
	t.Parallel()
	deploymentUUID := "destroy-cancel-0001-4000-8000-000000000001"
	appUUID := "cccc0008-0008-4000-8000-000000000008"
	var deployCalls atomic.Int32
	var cancelCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		deployCalls.Add(1)
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "queued",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != deploymentUUID {
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		cancelCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"message":         "Deployment cancelled successfully.",
			"deployment_uuid": deploymentUUID,
			"status":          "cancelled-by-user",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			acctest.DestroyRemoveResourceStep(srv.URL),
		},
	})
	if deployCalls.Load() != 1 {
		t.Fatalf("expected deploy only on create, got %d calls", deployCalls.Load())
	}
	if cancelCalls.Load() != 1 {
		t.Fatalf("expected one cancel on destroy, got %d", cancelCalls.Load())
	}
}

func TestDeploymentResource_DestroyFinishedIsAlreadyDone(t *testing.T) {
	t.Parallel()
	deploymentUUID := "destroy-done-0001-4000-8000-000000000001"
	appUUID := "cccc0018-0018-4000-8000-000000000018"
	var cancelCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "finished",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, r *http.Request) {
		cancelCalls.Add(1)
		http.Error(w, `{"message":"Deployment cannot be cancelled. Current status: finished"}`, http.StatusBadRequest)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			acctest.DestroyRemoveResourceStep(srv.URL),
		},
	})
	if cancelCalls.Load() != 0 {
		t.Fatalf("expected no cancel for a finished deployment, got %d", cancelCalls.Load())
	}
}

func TestDeploymentResource_DestroyCancelRaceIsDone(t *testing.T) {
	t.Parallel()
	deploymentUUID := "destroy-race-0001-4000-8000-000000000001"
	appUUID := "cccc0020-0020-4000-8000-000000000020"
	var cancelCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "in_progress",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, r *http.Request) {
		cancelCalls.Add(1)
		http.Error(w, `{"message":"Deployment cannot be cancelled. Current status: finished"}`, http.StatusBadRequest)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			acctest.DestroyRemoveResourceStep(srv.URL),
		},
	})
	if cancelCalls.Load() != 1 {
		t.Fatalf("expected one cancel attempt when the deploy was still in progress, got %d", cancelCalls.Load())
	}
}

func TestDeploymentResource_DestroyCancelFloorUndefinedApplication(t *testing.T) {
	t.Parallel()
	deploymentUUID := "destroy-floor-0001-4000-8000-000000000001"
	appUUID := "cccc0021-0021-4000-8000-000000000021"
	var cancelCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "in_progress",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", func(w http.ResponseWriter, r *http.Request) {
		cancelCalls.Add(1)
		http.Error(w, `{"message":"Failed to cancel deployment: Undefined variable $application"}`, http.StatusInternalServerError)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			acctest.DestroyRemoveResourceStep(srv.URL),
		},
	})
	if cancelCalls.Load() != 1 {
		t.Fatalf("expected one cancel on destroy, got %d", cancelCalls.Load())
	}
}

func TestDeploymentResource_DestroyCancelServerError(t *testing.T) {
	t.Parallel()
	deploymentUUID := "destroy-err-0001-4000-8000-000000000001"
	appUUID := "cccc0019-0019-4000-8000-000000000019"
	var gate acctest.DeleteOnceFailGate

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, deploymentUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"deployment_uuid": r.PathValue("uuid"),
			"status":          "in_progress",
		})
	})
	mux.HandleFunc("POST /api/v1/deployments/{uuid}/cancel", gate.Wrap(
		http.StatusOK,
		http.StatusInternalServerError,
		`{"message":"cancel failed"}`,
	))

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
			},
			acctest.DestroyExpectErrorStep(srv.URL, regexp.MustCompile(`Error cancelling deployment`), &gate),
		},
	})
}

func TestDeploymentResource_AdoptsQueuedDeploy(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0009-0009-4000-8000-000000000009"
	existingUUID := "existing-queued-0001-4000-8000-000000000001"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeploySkipped(w, appUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != appUUID {
			http.Error(w, `{"message":"Application not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"count": 1,
			"deployments": []map[string]any{{
				"deployment_uuid": existingUUID,
				"status":          "in_progress",
			}},
		})
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != existingUUID {
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": existingUUID,
			"status":          "in_progress",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", existingUUID),
					resource.TestCheckResourceAttr("coolify_deployment.test", "status", "in_progress"),
				),
			},
		},
	})
}

func TestDeploymentResource_PhantomDeployUUID(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0010-0010-4000-8000-000000000010"
	phantomUUID := "phantom-never-persisted-0001-4000-8000-0001"
	existingUUID := "existing-queued-0002-4000-8000-000000000002"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, phantomUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != appUUID {
			http.Error(w, `{"message":"Application not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"count": 1,
			"deployments": []map[string]any{{
				"deployment_uuid": existingUUID,
				"status":          "queued",
			}},
		})
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		if uuid != existingUUID {
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": uuid,
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", existingUUID),
				),
			},
		},
	})
}

func TestDeploymentResource_TransientGetAdoptsQueued(t *testing.T) {
	t.Parallel()
	appUUID := "cccc0011-0011-4000-8000-000000000011"
	phantomUUID := "phantom-never-persisted-0002-4000-8000-0002"
	existingUUID := "existing-queued-0003-4000-8000-000000000003"

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		if !requireDeployQueryUUID(w, r, appUUID) {
			return
		}
		writeDeployQueued(w, appUUID, phantomUUID)
	})
	mux.HandleFunc("GET /api/v1/deployments/applications/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("uuid") != appUUID {
			http.Error(w, `{"message":"Application not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"count": 1,
			"deployments": []map[string]any{{
				"deployment_uuid": existingUUID,
				"status":          "queued",
			}},
		})
	})
	mux.HandleFunc("GET /api/v1/deployments/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		if uuid == phantomUUID {
			http.Error(w, `{"message":"temporary failure"}`, http.StatusUnprocessableEntity)
			return
		}
		if uuid != existingUUID {
			http.Error(w, `{"message":"Deployment not found."}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment_uuid": uuid,
			"status":          "queued",
		})
	})

	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

resource "coolify_deployment" "test" {
  application_uuid = %q
}
`, srv.URL, appUUID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_deployment.test", "uuid", existingUUID),
				),
			},
		},
	})
}

func TestDeploymentResource_CreateAPIError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/deploy", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"validation failed"}`, http.StatusUnprocessableEntity)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_deployment" "test" {
  application_uuid = "550e8400-e29b-41d4-a716-446655440001"
}
`,
				ExpectError: regexp.MustCompile(`Error triggering deployment`),
			},
		},
	})
}

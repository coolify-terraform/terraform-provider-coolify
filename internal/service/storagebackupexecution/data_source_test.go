package storagebackupexecution_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	appUUID  = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
	storUUID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1"
	svcUUID  = "cccccccc-cccc-4ccc-8ccc-ccccccccccc1"
)

func executionsServer(t *testing.T, version string, status int, body string, query *string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{uuid}/storages/{storage}/backups/executions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if query != nil {
			*query = r.URL.RawQuery
		}
		mu.Unlock()
		if r.PathValue("uuid") != appUUID || r.PathValue("storage") != storUUID {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	return httptest.NewServer(acctest.WithVersionEndpointVersion(mux, version))
}

func TestStorageBackupExecutionsDataSource_Page(t *testing.T) {
	t.Parallel()
	var query string
	body := `{
		"uuid":"dddddddd-dddd-4ddd-8ddd-ddddddddddd1",
		"storage_uuid":"` + storUUID + `",
		"message_included":false,
		"page":1,"per_page":20,"total":2,
		"executions":[
			{"uuid":"eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2","status":"success","size":null,"filename":"b.tar","s3_uploaded":null,"local_storage_deleted":false,"s3_storage_deleted":false,"created_at":"2026-12-16T02:00:00Z","finished_at":"2026-12-16T02:01:00Z"},
			{"uuid":"eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1","status":"failed","size":4,"filename":null,"s3_uploaded":true,"local_storage_deleted":true,"s3_storage_deleted":false,"created_at":"2026-12-16T01:00:00Z","finished_at":null}
		]
	}`
	srv := executionsServer(t, "4.7.11", http.StatusOK, body, &query)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
  per_page         = 20
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "pagination.total", "2"),
				resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "pagination.per_page", "20"),
				resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "message_included", "false"),
				resource.TestCheckNoResourceAttr("data.coolify_storage_backup_executions.test", "page"),
				resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "executions.0.uuid", "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2"),
				resource.TestCheckNoResourceAttr("data.coolify_storage_backup_executions.test", "executions.0.size"),
				resource.TestCheckNoResourceAttr("data.coolify_storage_backup_executions.test", "executions.0.message"),
				resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "executions.1.status", "failed"),
			),
		}},
	})
	if query != "per_page=20" {
		t.Fatalf("query = %q", query)
	}
}

func TestStorageBackupExecutionsDataSource_ScheduleMissing(t *testing.T) {
	t.Parallel()
	srv := executionsServer(t, "4.7.11", http.StatusNotFound, `{"message":"Storage backup schedule not found."}`, nil)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
			ExpectError: regexp.MustCompile(`Storage backup schedule not found`),
		}},
	})
}

func TestStorageBackupExecutionsDataSource_RouteMissing(t *testing.T) {
	t.Parallel()
	srv := executionsServer(t, "4.7.11", http.StatusNotFound, `{"message":"Not found."}`, nil)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
			ExpectError: regexp.MustCompile(`does not serve the\s+storage backup execution list`),
		}},
	})
}

func TestStorageBackupExecutionsDataSource_PreviewCallsGET(t *testing.T) {
	t.Parallel()
	versions := []string{"4.8.0", "4.8.0-rc.1", "4.8.0-rc.2", "4.8.0-rc.1.20261216.1"}
	body := `{
		"uuid":"dddddddd-dddd-4ddd-8ddd-ddddddddddd1",
		"storage_uuid":"` + storUUID + `",
		"message_included":true,
		"page":1,"per_page":50,"total":1,
		"executions":[
			{"uuid":"eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1","status":"success","size":9,"filename":"a.tar","s3_uploaded":false,"local_storage_deleted":false,"s3_storage_deleted":false,"created_at":"2026-12-16T02:00:00Z","finished_at":"2026-12-16T02:01:00Z","message":"ok"}
		]
	}`
	for _, ver := range versions {
		t.Run(ver, func(t *testing.T) {
			t.Parallel()
			srv := executionsServer(t, ver, http.StatusOK, body, nil)
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "pagination.total", "1"),
						resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "uuid", "dddddddd-dddd-4ddd-8ddd-ddddddddddd1"),
						resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "executions.0.status", "success"),
						resource.TestCheckResourceAttr("data.coolify_storage_backup_executions.test", "executions.0.message", "ok"),
					),
				}},
			})
		})
	}
}

func TestStorageBackupExecutionsDataSource_PreviewScheduleMissing(t *testing.T) {
	t.Parallel()
	srv := executionsServer(t, "4.8.0-rc.2", http.StatusNotFound, `{"message":"Storage backup schedule not found."}`, nil)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
			ExpectError: regexp.MustCompile(`Storage backup schedule not found`),
		}},
	})
}

func TestStorageBackupExecutionsDataSource_PreviewUnmatched404(t *testing.T) {
	t.Parallel()
	srv := executionsServer(t, "4.8.0-rc.1", http.StatusNotFound, `{"message":"Not found."}`, nil)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
			ExpectError: regexp.MustCompile(`does not serve the\s+storage backup execution list`),
		}},
	})
}

func TestStorageBackupExecutionsDataSource_TwoParents(t *testing.T) {
	t.Parallel()
	srv := executionsServer(t, "4.7.11", http.StatusOK, `{"uuid":"x","storage_uuid":"y","message_included":false,"executions":[],"page":1,"per_page":50,"total":0}`, nil)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  service_uuid     = "` + svcUUID + `"
  storage_uuid     = "` + storUUID + `"
}
`,
			ExpectError: regexp.MustCompile(`Exactly one parent`),
		}},
	})
}

func TestStorageBackupExecutionsDataSource_UnknownSkipsRead(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
	}{
		{
			name: "storage_uuid",
			config: `
resource "terraform_data" "storage" {
  input = "11111111-1111-4111-8111-111111111111"
}

data "coolify_storage_backup_executions" "test" {
  application_uuid = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
  storage_uuid     = terraform_data.storage.output
}
`,
		},
		{
			name: "page",
			config: `
resource "terraform_data" "page" {
  input = 2
}

data "coolify_storage_backup_executions" "test" {
  application_uuid = "` + appUUID + `"
  storage_uuid     = "` + storUUID + `"
  page             = terraform_data.page.output
}
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var called atomic.Bool
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/backups/executions") {
					called.Store(true)
					t.Errorf("executions URL requested while %s is unknown: %s", tt.name, r.URL.RequestURI())
					http.Error(w, `{"message":"executions must not be read"}`, http.StatusInternalServerError)
					return
				}
				http.NotFound(w, r)
			})
			srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.11"))
			defer srv.Close()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
					Config:             acctest.ProviderBlockForURL(srv.URL) + tt.config,
				}},
			})
			if called.Load() {
				t.Fatalf("executions URL requested while %s is unknown", tt.name)
			}
		})
	}
}

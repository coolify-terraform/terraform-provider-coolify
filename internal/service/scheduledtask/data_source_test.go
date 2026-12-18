package scheduledtask_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestScheduledTasksDataSource_Application(t *testing.T) {
	t.Parallel()

	timeout600 := int64(600)
	timeout300 := int64(300)
	tasks := []client.ScheduledTask{
		{UUID: "st-1", Name: "backup-db", Command: "pg_dump mydb", Frequency: "0 0 * * *", Enabled: true, Container: "db", Timeout: &timeout600},
		{UUID: "st-2", Name: "cleanup-logs", Command: "rm -rf /tmp/logs/*", Frequency: "0 */6 * * *", Enabled: false, Container: "worker", Timeout: &timeout300},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{appUUID}/scheduled-tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("appUUID") != "cccc0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tasks)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_scheduled_tasks" "test" {
  application_uuid = "cccc0001-0001-4000-8000-000000000001"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.#", "2"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.name", "backup-db"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.command", "pg_dump mydb"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.frequency", "0 0 * * *"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.enabled", "true"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.container", "db"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.timeout", "600"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.1.name", "cleanup-logs"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.1.enabled", "false"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.1.container", "worker"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.1.timeout", "300"),
				),
			},
		},
	})
}

func TestScheduledTasksDataSource_InvalidUUID(t *testing.T) {
	t.Parallel()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: `data "coolify_scheduled_tasks" "test" {
  application_uuid = "not-a-valid-uuid"
}
`,
			ExpectError: acctest.UUIDValidationError(),
		}},
	})
}

func TestScheduledTasksDataSource_Service(t *testing.T) {
	t.Parallel()

	timeout90 := int64(90)
	tasks := []client.ScheduledTask{
		{UUID: "st-s1", Name: "health-check", Command: "curl http://localhost/health", Frequency: "*/5 * * * *", Enabled: true, Container: "api", Timeout: &timeout90},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/services/{svcUUID}/scheduled-tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("svcUUID") != "ffff0001-0001-4000-8000-000000000001" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tasks)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_scheduled_tasks" "test" {
  service_uuid = "ffff0001-0001-4000-8000-000000000001"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.#", "1"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.name", "health-check"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.command", "curl http://localhost/health"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.frequency", "*/5 * * * *"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.enabled", "true"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.container", "api"),
					resource.TestCheckResourceAttr("data.coolify_scheduled_tasks.test", "tasks.0.timeout", "90"),
				),
			},
		},
	})
}

func TestScheduledTasksDataSource_ClientError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_scheduled_tasks" "test" {
  application_uuid = "cccc0001-0001-4000-8000-000000000001"
}
`,
				ExpectError: regexp.MustCompile(`Error listing scheduled tasks`),
			},
		},
	})
}

func TestScheduledTasksDataSource_UnknownSkipsRead(t *testing.T) {
	t.Parallel()
	var called atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		t.Errorf("API requested while argument is unknown: %s", r.URL.RequestURI())
		http.Error(w, `{"message":"must not be read"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "terraform_data" "ref" {
  input = "11111111-1111-4111-8111-111111111111"
}

data "coolify_scheduled_tasks" "test" {
  application_uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

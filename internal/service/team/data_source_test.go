package team_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func newMockTeamServer() *httptest.Server {
	return httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/teams/1":
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id":          1,
				"name":        "Engineering",
				"description": "The engineering team",
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/teams/1/members":
			json.NewEncoder(w).Encode([]map[string]interface{}{
				{
					"id":    10,
					"name":  "Alice",
					"email": "alice@example.com",
				},
				{
					"id":    20,
					"name":  "Bob",
					"email": "bob@example.com",
				},
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))
}

func TestTeamDataSource_Read(t *testing.T) {
	t.Parallel()
	srv := newMockTeamServer()
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint  = %q
  token = "test-token"
}

data "coolify_team" "test" {
  id = 1
}
`, srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_team.test", "id", "1"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "name", "Engineering"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "description", "The engineering team"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.#", "2"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.0.id", "10"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.0.name", "Alice"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.0.email", "alice@example.com"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.1.id", "20"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.1.name", "Bob"),
					resource.TestCheckResourceAttr("data.coolify_team.test", "members.1.email", "bob@example.com"),
				),
			},
		},
	})
}

func TestTeamDataSource_NotFound(t *testing.T) {
	t.Parallel()
	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer mockSrv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "coolify" {
  endpoint = %q
  token    = "test-token"
}

data "coolify_team" "test" {
  id = 999
}
`, mockSrv.URL),
				ExpectError: regexp.MustCompile(`Error reading team`),
			},
		},
	})
}

func TestTeamDataSource_UnknownSkipsRead(t *testing.T) {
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
  input = 7
}

data "coolify_team" "test" {
  id = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

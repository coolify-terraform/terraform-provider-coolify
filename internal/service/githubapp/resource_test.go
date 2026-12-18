package githubapp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/githubapp"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/spectest"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// mockGitHubApp stores GitHub App data in the mock server.
type mockGitHubApp struct {
	ID               int64  `json:"id"`
	UUID             string `json:"uuid,omitempty"`
	Name             string `json:"name"`
	OrganizationName string `json:"organization,omitempty"`
	CustomUser       string `json:"custom_user,omitempty"`
	CustomPort       int64  `json:"custom_port,omitempty"`
	AppID            int64  `json:"app_id,omitempty"`
	InstallationID   int64  `json:"installation_id,omitempty"`
	ClientID         string `json:"client_id,omitempty"`
	WebhookSecret    string `json:"webhook_secret,omitempty"`
	IsSystemWide     bool   `json:"is_system_wide"`
	ClientSecret     string `json:"-"`
	PrivateKeyUUID   string `json:"-"`
}

// mockGitHubAppStore is a thread-safe in-memory store for mock GitHub Apps.
type mockGitHubAppStore struct {
	mu                   sync.Mutex
	apps                 map[int64]*mockGitHubApp
	counter              int64
	requireUpdateSecrets bool
}

func (s *mockGitHubAppStore) SetRequireUpdateSecrets(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requireUpdateSecrets = v
}

func (s *mockGitHubAppStore) RequireUpdateSecrets() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requireUpdateSecrets
}

func (s *mockGitHubAppStore) Create(name, orgName, customUser string, customPort, appID, installID int64, clientID, clientSecret, webhookSecret, privateKeyUUID string, isSystemWide bool) *mockGitHubApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counter++
	if customUser == "" {
		customUser = "git"
	}
	if customPort == 0 {
		customPort = 22
	}
	app := &mockGitHubApp{
		ID:               s.counter,
		UUID:             fmt.Sprintf("ghapp-uuid-%03d", s.counter),
		Name:             name,
		OrganizationName: orgName,
		CustomUser:       customUser,
		CustomPort:       customPort,
		AppID:            appID,
		InstallationID:   installID,
		ClientID:         clientID,
		WebhookSecret:    webhookSecret,
		IsSystemWide:     isSystemWide,
		ClientSecret:     clientSecret,
		PrivateKeyUUID:   privateKeyUUID,
	}
	s.apps[app.ID] = app
	return app
}

func (s *mockGitHubAppStore) Get(id int64) (*mockGitHubApp, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[id]
	return app, ok
}

func (s *mockGitHubAppStore) Update(id int64, upd mockGitHubAppUpdate) (*mockGitHubApp, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[id]
	if !ok {
		return nil, false
	}
	if upd.Name != nil {
		app.Name = *upd.Name
	}
	if upd.OrganizationName != nil {
		app.OrganizationName = *upd.OrganizationName
	}
	if upd.CustomUser != nil {
		app.CustomUser = *upd.CustomUser
	}
	if upd.CustomPort != nil {
		app.CustomPort = *upd.CustomPort
	}
	if upd.AppID != nil {
		app.AppID = *upd.AppID
	}
	if upd.InstallationID != nil {
		app.InstallationID = *upd.InstallationID
	}
	if upd.ClientID != nil {
		app.ClientID = *upd.ClientID
	}
	if upd.WebhookSecret != nil {
		app.WebhookSecret = *upd.WebhookSecret
	}
	if upd.ClientSecret != nil {
		app.ClientSecret = *upd.ClientSecret
	}
	if upd.PrivateKeyUUID != nil {
		app.PrivateKeyUUID = *upd.PrivateKeyUUID
	}
	return app, true
}

type mockGitHubAppUpdate struct {
	Name             *string `json:"name"`
	OrganizationName *string `json:"organization"`
	CustomUser       *string `json:"custom_user"`
	CustomPort       *int64  `json:"custom_port"`
	AppID            *int64  `json:"app_id"`
	InstallationID   *int64  `json:"installation_id"`
	ClientID         *string `json:"client_id"`
	WebhookSecret    *string `json:"webhook_secret"`
	ClientSecret     *string `json:"client_secret"`
	PrivateKeyUUID   *string `json:"private_key_uuid"`
}

func (s *mockGitHubAppStore) SetSystemWide(id int64, v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if app, ok := s.apps[id]; ok {
		app.IsSystemWide = v
	}
}

func (s *mockGitHubAppStore) Delete(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.apps[id]
	if ok {
		delete(s.apps, id)
	}
	return ok
}

func (s *mockGitHubAppStore) List() []*mockGitHubApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*mockGitHubApp, 0, len(s.apps))
	for _, a := range s.apps {
		result = append(result, a)
	}
	return result
}

func requireMockGitHubApp(w http.ResponseWriter, r *http.Request, store *mockGitHubAppStore) bool {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return false
	}

	if _, ok := store.Get(id); !ok {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return false
	}

	return true
}

// newMockCoolifyServer creates an httptest.Server that simulates the Coolify API for GitHub Apps.
func newMockCoolifyServer(auditT ...testing.TB) (*httptest.Server, *mockGitHubAppStore) {
	store := &mockGitHubAppStore{
		apps: make(map[int64]*mockGitHubApp),
	}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/v1/github-apps", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name             string `json:"name"`
			OrganizationName string `json:"organization"`
			APIURL           string `json:"api_url"`
			HTMLURL          string `json:"html_url"`
			CustomUser       string `json:"custom_user"`
			CustomPort       *int64 `json:"custom_port"`
			AppID            *int64 `json:"app_id"`
			InstallationID   *int64 `json:"installation_id"`
			ClientID         string `json:"client_id"`
			ClientSecret     string `json:"client_secret"`
			WebhookSecret    string `json:"webhook_secret"`
			PrivateKeyUUID   string `json:"private_key_uuid"`
			IsSystemWide     *bool  `json:"is_system_wide"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		if body.ClientSecret == "" || body.PrivateKeyUUID == "" {
			http.Error(w, `{"error":"client_secret and private_key_uuid required"}`, http.StatusUnprocessableEntity)
			return
		}

		var port int64
		if body.CustomPort != nil {
			port = *body.CustomPort
		}
		var appID int64
		if body.AppID != nil {
			appID = *body.AppID
		}
		var installID int64
		if body.InstallationID != nil {
			installID = *body.InstallationID
		}
		var systemWide bool
		if body.IsSystemWide != nil {
			systemWide = *body.IsSystemWide
		}
		app := store.Create(body.Name, body.OrganizationName, body.CustomUser, port, appID, installID, body.ClientID, body.ClientSecret, body.WebhookSecret, body.PrivateKeyUUID, systemWide)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(app)
	})

	mux.HandleFunc("GET /api/v1/github-apps", func(w http.ResponseWriter, r *http.Request) {
		apps := store.List()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(apps)
	})

	mux.HandleFunc("PATCH /api/v1/github-apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
			return
		}

		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		var extra map[string]any
		if err := json.Unmarshal(raw, &extra); err != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		if _, ok := extra["is_system_wide"]; ok {
			http.Error(w, `{"message":"The is_system_wide field is not allowed."}`, http.StatusUnprocessableEntity)
			return
		}

		var body mockGitHubAppUpdate
		if err := json.Unmarshal(raw, &body); err != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		if store.RequireUpdateSecrets() {
			if body.ClientSecret == nil || *body.ClientSecret == "" || body.PrivateKeyUUID == nil || *body.PrivateKeyUUID == "" {
				http.Error(w, `{"error":"client_secret and private_key_uuid required"}`, http.StatusUnprocessableEntity)
				return
			}
		}

		app, ok := store.Update(id, body)
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"message": "GitHub app updated successfully", "data": app})
	})

	mux.HandleFunc("DELETE /api/v1/github-apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
			return
		}

		if !store.Delete(id) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})
	})

	mux.HandleFunc("GET /api/v1/github-apps/{id}/repositories", func(w http.ResponseWriter, r *http.Request) {
		if !requireMockGitHubApp(w, r, store) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"repositories": []client.GitHubRepository{
			{Name: "repo-1", FullName: "testowner/repo-1", Private: false},
			{Name: "repo-2", FullName: "testowner/repo-2", Private: true},
		}})
	})

	mux.HandleFunc("GET /api/v1/github-apps/{id}/repositories/{owner}/{repo}/branches", func(w http.ResponseWriter, r *http.Request) {
		if !requireMockGitHubApp(w, r, store) {
			return
		}
		if r.PathValue("owner") != "testowner" || r.PathValue("repo") != "repo-1" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"branches": []client.GitHubBranch{
			{Name: "main"},
			{Name: "develop"},
		}})
	})

	handler := acctest.WithVersionEndpoint(mux)
	if len(auditT) > 0 {
		handler = spectest.WithSpecAudit(auditT[0], "coolify-v4", handler)
	}
	server := httptest.NewServer(handler)
	return server, store
}

func TestGitHubAppResource_Create(t *testing.T) {
	t.Parallel()
	server, store := newMockCoolifyServer(t)
	defer server.Close()

	config := testGitHubAppResourceConfig(server.URL, `
name             = "my-github-app"
app_id           = 12345
installation_id  = 67890
client_id        = "Iv1.abc123"
client_secret    = "secret123"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkGitHubAppDestroy(server.URL),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_github_app.test", "id"),
					resource.TestCheckResourceAttrSet("coolify_github_app.test", "uuid"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "name", "my-github-app"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "app_id", "12345"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "installation_id", "67890"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "client_id", "Iv1.abc123"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_user", "git"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_port", "22"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "is_system_wide", "false"),
					resource.TestCheckResourceAttrSet("coolify_github_app.test", "webhook_secret"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["coolify_github_app.test"]
						if !ok {
							return fmt.Errorf("resource not found in state")
						}

						secret := rs.Primary.Attributes["webhook_secret"]
						if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(secret) {
							return fmt.Errorf("expected generated webhook_secret to be 64 lowercase hex characters, got %q", secret)
						}
						if secret == "my-github-app-webhook" || secret == "terraform-provider-coolify" {
							return fmt.Errorf("expected generated webhook_secret to avoid predictable defaults, got %q", secret)
						}

						id, err := strconv.ParseInt(rs.Primary.Attributes["id"], 10, 64)
						if err != nil {
							return fmt.Errorf("parsing resource id: %w", err)
						}
						app, ok := store.Get(id)
						if !ok {
							return fmt.Errorf("mock github app %d not found", id)
						}
						if app.WebhookSecret != secret {
							return fmt.Errorf("expected API payload webhook_secret to match state")
						}
						if app.CustomUser != "git" || app.CustomPort != 22 {
							return fmt.Errorf("expected default custom_user/port, got %q/%d", app.CustomUser, app.CustomPort)
						}
						if app.ClientSecret != "secret123" {
							return fmt.Errorf("expected store client_secret %q, got %q", "secret123", app.ClientSecret)
						}
						if app.PrivateKeyUUID != "dddd0001-0001-4000-8000-000000000001" {
							return fmt.Errorf("expected store private_key_uuid %q, got %q", "dddd0001-0001-4000-8000-000000000001", app.PrivateKeyUUID)
						}

						return nil
					},
				),
			},
			// Plan idempotency
			{
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestGitHubAppResource_CustomSSHAndSystemWide(t *testing.T) {
	t.Parallel()
	server, store := newMockCoolifyServer(t)
	defer server.Close()

	config := testGitHubAppResourceConfig(server.URL, `
name             = "enterprise-gh"
app_id           = 111
installation_id  = 222
client_id        = "Iv1.ent"
client_secret    = "secret"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
custom_user      = "gitolite"
custom_port       = 2222
is_system_wide   = true
`)
	updated := testGitHubAppResourceConfig(server.URL, `
name             = "enterprise-gh"
app_id           = 111
installation_id  = 222
client_id        = "Iv1.ent"
client_secret    = "secret"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
custom_user      = "git"
custom_port       = 22
is_system_wide   = false
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_user", "gitolite"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_port", "2222"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "is_system_wide", "true"),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources["coolify_github_app.test"]
						id, _ := strconv.ParseInt(rs.Primary.Attributes["id"], 10, 64)
						app, ok := store.Get(id)
						if !ok {
							return fmt.Errorf("app missing")
						}
						if app.CustomUser != "gitolite" || app.CustomPort != 2222 || !app.IsSystemWide {
							return fmt.Errorf("POST body not applied: %+v", app)
						}
						return nil
					},
				),
			},
			{
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_github_app.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_user", "git"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "custom_port", "22"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "is_system_wide", "false"),
				),
			},
		},
	})
}

func TestGitHubAppResource_UnconfiguredSystemWideDriftDoesNotReplace(t *testing.T) {
	t.Parallel()
	server, store := newMockCoolifyServer(t)
	defer server.Close()

	config := testGitHubAppResourceConfig(server.URL, `
name             = "drift-gh"
app_id           = 11
installation_id  = 22
client_id        = "Iv1.drift"
client_secret    = "secret"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  resource.TestCheckResourceAttr("coolify_github_app.test", "is_system_wide", "false"),
			},
			{
				PreConfig: func() {
					store.SetSystemWide(1, true)
				},
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("coolify_github_app.test", plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

func TestGitHubAppResource_InvalidCustomPort(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testGitHubAppResourceConfig(server.URL, `
name             = "bad-port"
app_id           = 1
installation_id  = 2
client_id        = "Iv1.x"
client_secret    = "s"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
custom_port      = 70000
`),
			ExpectError: regexp.MustCompile(`(?i)65535|between|Attribute`),
		}},
	})
}

func TestGitHubAppResource_Update(t *testing.T) {
	t.Parallel()
	server, store := newMockCoolifyServer()
	defer server.Close()
	store.SetRequireUpdateSecrets(true)

	initialConfig := testGitHubAppResourceConfig(server.URL, `
name             = "my-github-app"
app_id           = 12345
installation_id  = 67890
client_id        = "Iv1.abc123"
client_secret    = "secret123"
webhook_secret   = "hook-secret-1"
private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
`)
	updatedConfig := testGitHubAppResourceConfig(server.URL, `
name             = "my-github-app-updated"
app_id           = 54321
installation_id  = 99999
client_id        = "Iv1.xyz789"
client_secret    = "secret456"
webhook_secret   = "hook-secret-2"
private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: initialConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_github_app.test", "id"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "name", "my-github-app"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "webhook_secret", "hook-secret-1"),
					checkGitHubAppStoreSecrets(store, "secret123", "dddd0001-0001-4000-8000-000000000001"),
				),
			},
			{
				Config: updatedConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_github_app.test", "name", "my-github-app-updated"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "app_id", "54321"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "installation_id", "99999"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "client_id", "Iv1.xyz789"),
					resource.TestCheckResourceAttr("coolify_github_app.test", "webhook_secret", "hook-secret-2"),
					checkGitHubAppStoreSecrets(store, "secret456", "dddd0002-0002-4000-8000-000000000002"),
				),
			},
			// Plan idempotency after update
			{
				Config:             updatedConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestGitHubAppResource_CreateUsesCreateResponse(t *testing.T) {
	t.Parallel()

	store := &mockGitHubAppStore{apps: make(map[int64]*mockGitHubApp)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/github-apps", func(w http.ResponseWriter, r *http.Request) {
		var body client.CreateGitHubAppIntegrationInput
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}

		var port int64
		if body.CustomPort != nil {
			port = *body.CustomPort
		}
		var systemWide bool
		if body.IsSystemWide != nil {
			systemWide = *body.IsSystemWide
		}
		createdApp := store.Create(body.Name, body.OrganizationName, body.CustomUser, port, body.AppID, body.InstallationID, body.ClientID, body.ClientSecret, body.WebhookSecret, body.PrivateKeyUUID, systemWide)
		responseApp := *createdApp
		responseApp.UUID = "ghapp-create-response"

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(responseApp)
	})
	mux.HandleFunc("GET /api/v1/github-apps", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(store.List())
	})
	mux.HandleFunc("DELETE /api/v1/github-apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
			return
		}
		if !store.Delete(id) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	server := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer server.Close()

	config := testGitHubAppResourceConfig(server.URL, `
name              = "create-response"
organization_name = "acme"
app_id            = 12345
installation_id   = 67890
client_id         = "Iv1.readback"
client_secret     = "secret123"
webhook_secret    = "hook-secret"
private_key_uuid  = "dddd0001-0001-4000-8000-000000000001"
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy:             checkGitHubAppDestroy(server.URL),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("coolify_github_app.test", "id"),
				resource.TestCheckResourceAttr("coolify_github_app.test", "uuid", "ghapp-create-response"),
				resource.TestCheckResourceAttr("coolify_github_app.test", "name", "create-response"),
				resource.TestCheckResourceAttr("coolify_github_app.test", "organization_name", "acme"),
				resource.TestCheckResourceAttr("coolify_github_app.test", "webhook_secret", "hook-secret"),
			),
		}},
	})
}

func TestGitHubAppResource_Import(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "import-app"
  app_id          = 11111
  installation_id = 22222
  client_id       = "Iv1.import"
  client_secret   = "importsecret"
  private_key_uuid = "dddd0003-0003-4000-8000-000000000003"
}
`,
				Check: resource.TestCheckResourceAttrSet("coolify_github_app.test", "id"),
			},
			{
				ResourceName:                         "coolify_github_app.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "app_id",
				ImportStateVerifyIgnore:              []string{"client_secret", "webhook_secret", "private_key_uuid"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources["coolify_github_app.test"]
					if !ok {
						return "", fmt.Errorf("resource not found")
					}
					return rs.Primary.Attributes["app_id"], nil
				},
			},
		},
	})
}

func TestGitHubAppResource_Disappears(t *testing.T) {
	t.Parallel()
	server, store := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "disappearing-app"
  app_id          = 99999
  installation_id = 88888
  client_id       = "Iv1.disappear"
  client_secret   = "disappearsecret"
  private_key_uuid = "dddd0004-0004-4000-8000-000000000004"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("coolify_github_app.test", "id"),
					// Delete the GitHub App out-of-band to simulate external deletion.
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["coolify_github_app.test"]
						if !ok {
							return fmt.Errorf("resource not found in state")
						}
						idStr := rs.Primary.Attributes["id"]
						id, err := strconv.ParseInt(idStr, 10, 64)
						if err != nil {
							return fmt.Errorf("invalid resource id %q: %w", idStr, err)
						}
						store.Delete(id)
						return nil
					},
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestGitHubAppsDataSource(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "first" {
  name            = "first-app"
  app_id          = 111
  installation_id = 222
  client_id       = "Iv1.first"
  client_secret   = "firstsecret"
  private_key_uuid = "dddd0005-0005-4000-8000-000000000005"
}

resource "coolify_github_app" "second" {
  name            = "second-app"
  app_id          = 333
  installation_id = 444
  client_id       = "Iv1.second"
  client_secret   = "secondsecret"
  private_key_uuid = "dddd0006-0006-4000-8000-000000000006"
}

data "coolify_github_apps" "all" {
  depends_on = [coolify_github_app.first, coolify_github_app.second]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_github_apps.all", "github_apps.#", "2"),
				),
			},
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "first" {
  name            = "first-app"
  app_id          = 111
  installation_id = 222
  client_id       = "Iv1.first"
  client_secret   = "firstsecret"
  private_key_uuid = "dddd0005-0005-4000-8000-000000000005"
}

resource "coolify_github_app" "second" {
  name            = "second-app"
  app_id          = 333
  installation_id = 444
  client_id       = "Iv1.second"
  client_secret   = "secondsecret"
  private_key_uuid = "dddd0006-0006-4000-8000-000000000006"
}

data "coolify_github_apps" "filtered" {
  depends_on = [coolify_github_app.first, coolify_github_app.second]
  filter {
    name   = "name"
    values = ["second-app"]
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_github_apps.filtered", "github_apps.#", "1"),
					resource.TestCheckResourceAttr("data.coolify_github_apps.filtered", "github_apps.0.name", "second-app"),
				),
			},
		},
	})
}

func TestGitHubAppRepositoriesDataSource(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "repos-test-app"
  app_id          = 555
  installation_id = 666
  client_id       = "Iv1.repos"
  client_secret   = "repossecret"
  private_key_uuid = "dddd0007-0007-4000-8000-000000000007"
}

data "coolify_github_app_repositories" "test" {
  github_app_id = coolify_github_app.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.#", "2"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.0.name", "repo-1"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.0.full_name", "testowner/repo-1"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.0.private", "false"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.1.name", "repo-2"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.1.full_name", "testowner/repo-2"),
					resource.TestCheckResourceAttr("data.coolify_github_app_repositories.test", "repositories.1.private", "true"),
				),
			},
		},
	})
}

func TestGitHubAppBranchesDataSource(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "branches-test-app"
  app_id          = 777
  installation_id = 888
  client_id       = "Iv1.branches"
  client_secret   = "branchessecret"
  private_key_uuid = "dddd0008-0008-4000-8000-000000000008"
}

data "coolify_github_app_branches" "test" {
  github_app_id = coolify_github_app.test.id
  owner         = "testowner"
  repo          = "repo-1"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_github_app_branches.test", "branches.#", "2"),
					resource.TestCheckResourceAttr("data.coolify_github_app_branches.test", "branches.0.name", "main"),
					resource.TestCheckResourceAttr("data.coolify_github_app_branches.test", "branches.1.name", "develop"),
				),
			},
		},
	})
}

func TestGitHubAppDataSource(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "ds-test-app"
  app_id          = 11111
  installation_id = 22222
  client_id       = "Iv1.dstest"
  client_secret   = "dstestsecret"
  private_key_uuid = "dddd0009-0009-4000-8000-000000000009"
}

data "coolify_github_app" "test" {
  id = coolify_github_app.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.coolify_github_app.test", "id"),
					resource.TestCheckResourceAttr("data.coolify_github_app.test", "name", "ds-test-app"),
					resource.TestCheckResourceAttr("data.coolify_github_app.test", "app_id", "11111"),
					resource.TestCheckResourceAttr("data.coolify_github_app.test", "installation_id", "22222"),
					resource.TestCheckResourceAttr("data.coolify_github_app.test", "client_id", "Iv1.dstest"),
				),
			},
		},
	})
}

func TestGitHubAppDataSource_NotFound(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
data "coolify_github_app" "test" {
  id = 999
}
`,
				ExpectError: regexp.MustCompile("Error reading GitHub App"),
			},
		},
	})
}

func TestGitHubAppsDataSource_ClientError(t *testing.T) {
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
data "coolify_github_apps" "test" {}
`,
				ExpectError: regexp.MustCompile(`Error listing GitHub Apps`),
			},
		},
	})
}

func TestGitHubAppRepositoriesDataSource_ClientError(t *testing.T) {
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
data "coolify_github_app_repositories" "test" {
  github_app_id = 123
}
`,
				ExpectError: regexp.MustCompile(`Error listing repositories`),
			},
		},
	})
}

func TestGitHubAppBranchesDataSource_ClientError(t *testing.T) {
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
data "coolify_github_app_branches" "test" {
  github_app_id = 123
  owner         = "testowner"
  repo          = "testrepo"
}
`,
				ExpectError: regexp.MustCompile(`Error listing branches`),
			},
		},
	})
}

func TestGitHubAppResource_ImportBadID(t *testing.T) {
	t.Parallel()
	server, _ := newMockCoolifyServer()
	defer server.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(server.URL) + `
resource "coolify_github_app" "test" {
  name            = "import-bad-id"
  app_id          = 12345
  installation_id = 67890
  client_id       = "Iv1.badid"
  client_secret   = "badidsecret"
  private_key_uuid = "dddd0010-0010-4000-8000-000000000010"
}
`,
			},
			{
				ResourceName:  "coolify_github_app.test",
				ImportState:   true,
				ImportStateId: "not-a-number",
				ExpectError:   regexp.MustCompile("Invalid Import ID"),
			},
		},
	})
}

func TestGitHubAppResource_CreateAPIError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/github-apps", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"validation failed"}`, http.StatusUnprocessableEntity)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpoint(mux))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_github_app" "test" {
  name             = "will-fail"
  app_id           = 12345
  installation_id  = 67890
  client_id        = "Iv1.abc123"
  client_secret    = "secret123"
  private_key_uuid = "dddd0001-0001-4000-8000-000000000001"
}
`,
				ExpectError: regexp.MustCompile(`Error creating GitHub App`),
			},
		},
	})
}

func testGitHubAppResourceConfig(endpoint, attrs string) string {
	return acctest.TestResourceConfig(endpoint, "coolify_github_app", "test", attrs)
}

func checkGitHubAppStoreSecrets(store *mockGitHubAppStore, clientSecret, privateKeyUUID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["coolify_github_app.test"]
		if !ok {
			return fmt.Errorf("resource not found in state")
		}
		id, err := strconv.ParseInt(rs.Primary.Attributes["id"], 10, 64)
		if err != nil {
			return fmt.Errorf("parsing resource id: %w", err)
		}
		app, ok := store.Get(id)
		if !ok {
			return fmt.Errorf("mock github app %d not found", id)
		}
		if app.ClientSecret != clientSecret {
			return fmt.Errorf("expected store client_secret %q, got %q", clientSecret, app.ClientSecret)
		}
		if app.PrivateKeyUUID != privateKeyUUID {
			return fmt.Errorf("expected store private_key_uuid %q, got %q", privateKeyUUID, app.PrivateKeyUUID)
		}
		return nil
	}
}

// checkGitHubAppDestroy verifies that all coolify_github_app resources have
// been removed from the mock server. The standard acctest.CheckDestroy helper
// looks up by "uuid", but GitHub Apps use a numeric "id" attribute instead.
func checkGitHubAppDestroy(serverURL string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "coolify_github_app" {
				continue
			}
			idStr := rs.Primary.Attributes["id"]
			if idStr == "" {
				continue
			}
			id, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid id %q: %w", idStr, err)
			}
			resp, err := http.Get(serverURL + "/api/v1/github-apps")
			if err != nil {
				return fmt.Errorf("error checking destroy for coolify_github_app/%s: %w", idStr, err)
			}
			var apps []mockGitHubApp
			decodeErr := json.NewDecoder(resp.Body).Decode(&apps)
			resp.Body.Close()
			if decodeErr != nil {
				return fmt.Errorf("decoding GitHub Apps destroy check response: %w", decodeErr)
			}
			for _, app := range apps {
				if app.ID == id {
					return fmt.Errorf("coolify_github_app %s still exists", idStr)
				}
			}
		}
		return nil
	}
}

func TestGitHubAppResource_UpgradeStateV0(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	res := githubapp.NewResource()

	// Get current (v1) schema.
	var schemaResp fwresource.SchemaResponse
	res.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)

	// Get v0 upgrader.
	upgraders := res.(fwresource.ResourceWithUpgradeState).UpgradeState(ctx)
	v0Up, ok := upgraders[0]
	if !ok {
		t.Fatal("v0 state upgrader not found")
	}

	// Build v0 raw state with the old "private_key" field (raw PEM content).
	v0Raw := tftypes.NewValue(
		v0Up.PriorSchema.Type().TerraformType(ctx),
		map[string]tftypes.Value{
			"id":                tftypes.NewValue(tftypes.Number, 42),
			"uuid":              tftypes.NewValue(tftypes.String, "gh-app-uuid-001"),
			"name":              tftypes.NewValue(tftypes.String, "my-github-app"),
			"organization_name": tftypes.NewValue(tftypes.String, "my-org"),
			"app_id":            tftypes.NewValue(tftypes.Number, 111),
			"installation_id":   tftypes.NewValue(tftypes.Number, 222),
			"client_id":         tftypes.NewValue(tftypes.String, "Iv1.test"),
			"client_secret":     tftypes.NewValue(tftypes.String, "secret-value"),
			"webhook_secret":    tftypes.NewValue(tftypes.String, "webhook-secret"),
			"private_key":       tftypes.NewValue(tftypes.String, "-----BEGIN RSA PRIVATE KEY-----\nfake\n-----END RSA PRIVATE KEY-----"),
		},
	)
	priorState := tfsdk.State{
		Schema: *v0Up.PriorSchema,
		Raw:    v0Raw,
	}

	// Prepare empty v1 state for the upgrader to populate.
	newState := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}

	req := fwresource.UpgradeStateRequest{State: &priorState}
	resp := fwresource.UpgradeStateResponse{State: newState}
	v0Up.StateUpgrader(ctx, req, &resp)

	// The upgrader should NOT produce errors (it emits a warning instead).
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics.Errors())
	}

	// It should produce a warning about the private_key -> private_key_uuid rename.
	warnings := resp.Diagnostics.Warnings()
	if len(warnings) == 0 {
		t.Fatal("expected a warning about private_key rename, got none")
	}
	found := false
	for _, w := range warnings {
		if w.Summary() == "State migrated: private_key renamed to private_key_uuid" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected warning about private_key rename, got: %v", warnings)
	}

	// Verify core fields were preserved.
	var name, uuid, clientID, clientSecret, webhookSecret, orgName types.String
	var id, appID, installationID types.Int64
	for _, tc := range []struct {
		name string
		dest any
	}{
		{"name", &name},
		{"uuid", &uuid},
		{"client_id", &clientID},
		{"client_secret", &clientSecret},
		{"webhook_secret", &webhookSecret},
		{"organization_name", &orgName},
		{"id", &id},
		{"app_id", &appID},
		{"installation_id", &installationID},
	} {
		if diags := resp.State.GetAttribute(ctx, path.Root(tc.name), tc.dest); diags.HasError() {
			t.Fatalf("failed to get state attribute %q: %v", tc.name, diags)
		}
	}

	if name.ValueString() != "my-github-app" {
		t.Errorf("name = %q, want %q", name.ValueString(), "my-github-app")
	}
	if uuid.ValueString() != "gh-app-uuid-001" {
		t.Errorf("uuid = %q, want %q", uuid.ValueString(), "gh-app-uuid-001")
	}
	if clientID.ValueString() != "Iv1.test" {
		t.Errorf("client_id = %q, want %q", clientID.ValueString(), "Iv1.test")
	}
	if clientSecret.ValueString() != "secret-value" {
		t.Errorf("client_secret = %q, want %q", clientSecret.ValueString(), "secret-value")
	}
	if webhookSecret.ValueString() != "webhook-secret" {
		t.Errorf("webhook_secret = %q, want %q", webhookSecret.ValueString(), "webhook-secret")
	}
	if orgName.ValueString() != "my-org" {
		t.Errorf("organization_name = %q, want %q", orgName.ValueString(), "my-org")
	}
	if id.ValueInt64() != 42 {
		t.Errorf("id = %d, want 42", id.ValueInt64())
	}
	if appID.ValueInt64() != 111 {
		t.Errorf("app_id = %d, want 111", appID.ValueInt64())
	}
	if installationID.ValueInt64() != 222 {
		t.Errorf("installation_id = %d, want 222", installationID.ValueInt64())
	}

	// private_key_uuid is null. A raw PEM cannot become a UUID, and
	// Terraform rejects unknown values in upgraded state.
	var pkUUID types.String
	if diags := resp.State.GetAttribute(ctx, path.Root("private_key_uuid"), &pkUUID); diags.HasError() {
		t.Fatalf("failed to get state attribute %q: %v", "private_key_uuid", diags)
	}
	if !pkUUID.IsNull() {
		t.Errorf("private_key_uuid = %#v, want null", pkUUID)
	}
}

func TestGitHubAppDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_github_app" "test" {
  id = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

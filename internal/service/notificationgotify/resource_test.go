package notificationgotify_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationcommon"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type mockGotify struct {
	mu       sync.Mutex
	Enabled  bool
	URL      string
	Token    string
	lastBody map[string]interface{}
	notificationcommon.EventStore
}

func (m *mockGotify) snapshot() map[string]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]interface{}{
		"id":             1,
		"team_id":        0,
		"gotify_enabled": m.Enabled,
		"gotify_url":     m.URL,
		"gotify_token":   m.Token,
	}
	m.PutSnapshot(out, "gotify")
	return out
}

func newMockServer(store *mockGotify) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/notifications/gotify", func(w http.ResponseWriter, _ *http.Request) {
		notificationcommon.WriteJSON(w, store.snapshot())
	})
	mux.HandleFunc("PATCH /api/v1/notifications/gotify", func(w http.ResponseWriter, r *http.Request) {
		body, ok := notificationcommon.DecodeJSONBody(w, r)
		if !ok {
			return
		}
		store.mu.Lock()
		store.lastBody = body
		notificationcommon.BoolFromBody(body, "gotify_enabled", &store.Enabled)
		notificationcommon.StringFromBody(body, "gotify_url", &store.URL)
		notificationcommon.StringFromBody(body, "gotify_token", &store.Token)
		store.ApplyBody("gotify", body)
		store.mu.Unlock()
		notificationcommon.WriteJSON(w, store.snapshot())
	})
	return httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
}

func TestGotifyNotificationResource_CreateUpdateImport(t *testing.T) {
	t.Parallel()
	store := &mockGotify{
		EventStore: notificationcommon.EventStore{DeploymentFailure: true},
	}
	srv := newMockServer(store)
	defer srv.Close()

	create := `
  enabled            = true
  url                = "https://gotify.example"
  token              = "app-token"
  deployment_failure = true
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", create),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "id", "current"),
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "enabled", "true"),
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "url", "https://gotify.example"),
					resource.TestCheckResourceAttr("coolify_notification_gotify.test", "deployment_failure", "true"),
					func(*terraform.State) error {
						store.mu.Lock()
						defer store.mu.Unlock()
						if store.URL != "https://gotify.example" || store.Token != "app-token" || !store.Enabled || !store.DeploymentFailure {
							return fmt.Errorf("url=%q token=%q enabled=%v failure=%v", store.URL, store.Token, store.Enabled, store.DeploymentFailure)
						}
						return nil
					},
				),
			},
			{
				Config:             acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", create),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled            = true
  url                = "https://gotify.example"
  token              = "app-token"
  deployment_failure = true
  server_auto_update = true
`),
				Check: resource.TestCheckResourceAttr("coolify_notification_gotify.test", "server_auto_update", "true"),
			},
			{
				ResourceName:            "coolify_notification_gotify.test",
				ImportState:             true,
				ImportStateId:           "current",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"url", "token"},
			},
		},
	})
}

func TestGotifyNotificationResource_URLChangeResendsToken(t *testing.T) {
	t.Parallel()
	store := &mockGotify{Token: "app-token", URL: "https://gotify.example", Enabled: true}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.example"
  token   = "app-token"
`),
			},
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.other"
  token   = "app-token"
`),
				Check: func(*terraform.State) error {
					store.mu.Lock()
					defer store.mu.Unlock()
					if store.lastBody["gotify_url"] != "https://gotify.other" || store.lastBody["gotify_token"] != "app-token" {
						return fmt.Errorf("url change body = %#v", store.lastBody)
					}
					return nil
				},
			},
		},
	})
}

func TestGotifyNotificationResource_EventUpdateOmitsSecrets(t *testing.T) {
	t.Parallel()
	store := &mockGotify{Token: "app-token", URL: "https://gotify.example", Enabled: true}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled            = true
  url                = "https://gotify.example"
  token              = "app-token"
  deployment_failure = true
`),
			},
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled            = true
  url                = "https://gotify.example"
  token              = "app-token"
  deployment_failure = false
`),
				Check: func(*terraform.State) error {
					store.mu.Lock()
					defer store.mu.Unlock()
					if _, ok := store.lastBody["gotify_url"]; ok {
						return fmt.Errorf("event update sent url: %#v", store.lastBody)
					}
					if _, ok := store.lastBody["gotify_token"]; ok {
						return fmt.Errorf("event update sent token: %#v", store.lastBody)
					}
					return nil
				},
			},
		},
	})
}

func TestGotifyNotificationResource_PreservesOmittedToken(t *testing.T) {
	t.Parallel()
	store := &mockGotify{}
	srv := newMockServer(store)
	defer srv.Close()

	cfg := acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.example"
  token   = "app-token"
`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(*terraform.State) error {
					store.mu.Lock()
					store.Token = ""
					store.mu.Unlock()
					return nil
				},
			},
			{
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestGotifyNotificationResource_RejectsOlderCoolify(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /api/v1/notifications/gotify", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"should not be called"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.11"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.example"
`),
			ExpectError: regexp.MustCompile(`preview / next`),
		}},
	})
}

func TestGotifyNotificationResource_InvalidImport(t *testing.T) {
	t.Parallel()
	store := &mockGotify{}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = false
`),
			},
			{
				ResourceName:  "coolify_notification_gotify.test",
				ImportState:   true,
				ImportStateId: "not-current",
				ExpectError:   regexp.MustCompile(`team singleton|import with id "current"`),
			},
		},
	})
}

func TestGotifyNotificationResource_DestroyDisables(t *testing.T) {
	t.Parallel()
	store := &mockGotify{Token: "keep-me", URL: "https://gotify.example"}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			store.mu.Lock()
			defer store.mu.Unlock()
			if store.Enabled {
				return fmt.Errorf("expected gotify_enabled false after destroy")
			}
			if store.Token != "keep-me" && store.Token != "app-token" {
				return fmt.Errorf("destroy cleared token %q", store.Token)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.example"
  token   = "app-token"
`),
			Check: resource.TestCheckResourceAttr("coolify_notification_gotify.test", "enabled", "true"),
		}},
	})
}

func TestGotifyNotificationResource_UpdateRejected(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/notifications/gotify", func(w http.ResponseWriter, _ *http.Request) {
		notificationcommon.WriteJSON(w, map[string]interface{}{
			"id": 1, "gotify_enabled": false,
		})
	})
	mux.HandleFunc("PATCH /api/v1/notifications/gotify", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Validation failed."}`))
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_gotify", "test", `
  enabled = true
  url     = "https://gotify.example"
`),
			ExpectError: regexp.MustCompile(`Validation failed|422`),
		}},
	})
}

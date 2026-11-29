package notificationntfy_test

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

type mockNtfy struct {
	mu               sync.Mutex
	Enabled          bool
	URL              string
	Topic            string
	AuthMethod       string
	Token            string
	ServerAutoUpdate bool
	PrioritySuccess  int
	PriorityInfo     int
	PriorityWarning  int
	PriorityError    int
	notificationcommon.EventStore
}

func (m *mockNtfy) snapshot() map[string]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]interface{}{
		"id":                                    1,
		"team_id":                               0,
		"ntfy_enabled":                          m.Enabled,
		"ntfy_url":                              m.URL,
		"ntfy_topic":                            m.Topic,
		"ntfy_auth_method":                      m.AuthMethod,
		"ntfy_token":                            m.Token,
		"server_auto_update_ntfy_notifications": m.ServerAutoUpdate,
		"ntfy_priority_success_events":          m.PrioritySuccess,
		"ntfy_priority_info_events":             m.PriorityInfo,
		"ntfy_priority_warning_events":          m.PriorityWarning,
		"ntfy_priority_error_events":            m.PriorityError,
	}
	m.PutSnapshot(out, "ntfy")
	return out
}

func intFromBody(body map[string]interface{}, key string, dst *int) {
	v, ok := body[key].(float64)
	if ok {
		*dst = int(v)
	}
}

func newMockServer(store *mockNtfy) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/notifications/ntfy", func(w http.ResponseWriter, _ *http.Request) {
		notificationcommon.WriteJSON(w, store.snapshot())
	})
	mux.HandleFunc("PATCH /api/v1/notifications/ntfy", func(w http.ResponseWriter, r *http.Request) {
		body, ok := notificationcommon.DecodeJSONBody(w, r)
		if !ok {
			return
		}
		store.mu.Lock()
		notificationcommon.BoolFromBody(body, "ntfy_enabled", &store.Enabled)
		notificationcommon.StringFromBody(body, "ntfy_url", &store.URL)
		notificationcommon.StringFromBody(body, "ntfy_topic", &store.Topic)
		notificationcommon.StringFromBody(body, "ntfy_auth_method", &store.AuthMethod)
		notificationcommon.StringFromBody(body, "ntfy_token", &store.Token)
		notificationcommon.BoolFromBody(body, "server_auto_update_ntfy_notifications", &store.ServerAutoUpdate)
		intFromBody(body, "ntfy_priority_success_events", &store.PrioritySuccess)
		intFromBody(body, "ntfy_priority_info_events", &store.PriorityInfo)
		intFromBody(body, "ntfy_priority_warning_events", &store.PriorityWarning)
		intFromBody(body, "ntfy_priority_error_events", &store.PriorityError)
		store.ApplyBody("ntfy", body)
		store.mu.Unlock()
		notificationcommon.WriteJSON(w, store.snapshot())
	})
	return httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.8.0-rc.1"))
}

func TestNtfyNotificationResource_CreateUpdateImport(t *testing.T) {
	t.Parallel()
	store := &mockNtfy{
		EventStore:      notificationcommon.EventStore{DeploymentFailure: true},
		PrioritySuccess: 2, PriorityInfo: 3, PriorityWarning: 4, PriorityError: 5,
	}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_ntfy", "test", `
  enabled            = true
  url                = "https://ntfy.example"
  topic              = "deploys"
  auth_method        = "token"
  token              = "tk-test"
  deployment_failure = true
  priority_error     = 5
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "id", "current"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "enabled", "true"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "topic", "deploys"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "auth_method", "token"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "priority_success", "2"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "server_auto_update", "false"),
					func(*terraform.State) error {
						store.mu.Lock()
						defer store.mu.Unlock()
						if store.URL != "https://ntfy.example" || store.Token != "tk-test" || !store.DeploymentFailure {
							return fmt.Errorf("url=%q token=%q failure=%v", store.URL, store.Token, store.DeploymentFailure)
						}
						return nil
					},
				),
			},
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_ntfy", "test", `
  enabled              = true
  url                  = "https://ntfy.example"
  topic                = "deploys"
  auth_method          = "token"
  token                = "tk-test"
  deployment_failure   = true
  server_auto_update   = true
  priority_error       = 4
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "server_auto_update", "true"),
					resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "priority_error", "4"),
				),
			},
			{
				ResourceName:            "coolify_notification_ntfy.test",
				ImportState:             true,
				ImportStateId:           "current",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"url", "topic", "token", "username", "password"},
			},
		},
	})
}

func TestNtfyNotificationResource_RejectsOlderCoolify(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /api/v1/notifications/ntfy", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"should not be called"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.10"))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_ntfy", "test", `
  enabled = true
  url     = "https://ntfy.example"
  topic   = "deploys"
`),
			ExpectError: regexp.MustCompile(`require Coolify >= 4.8.0`),
		}},
	})
}

func TestNtfyNotificationResource_InvalidImport(t *testing.T) {
	t.Parallel()
	store := &mockNtfy{PrioritySuccess: 2, PriorityInfo: 3, PriorityWarning: 4, PriorityError: 5}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_ntfy", "test", `
  enabled = false
`),
			},
			{
				ResourceName:  "coolify_notification_ntfy.test",
				ImportState:   true,
				ImportStateId: "not-current",
				ExpectError:   regexp.MustCompile(`team singleton|import with id "current"`),
			},
		},
	})
}

func TestNtfyNotificationResource_DestroyDisables(t *testing.T) {
	t.Parallel()
	store := &mockNtfy{PrioritySuccess: 2, PriorityInfo: 3, PriorityWarning: 4, PriorityError: 5}
	srv := newMockServer(store)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			store.mu.Lock()
			defer store.mu.Unlock()
			if store.Enabled {
				return fmt.Errorf("expected ntfy_enabled false after destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: acctest.TestResourceConfig(srv.URL, "coolify_notification_ntfy", "test", `
  enabled = true
  url     = "https://ntfy.example"
  topic   = "deploys"
`),
			Check: resource.TestCheckResourceAttr("coolify_notification_ntfy.test", "enabled", "true"),
		}},
	})
}

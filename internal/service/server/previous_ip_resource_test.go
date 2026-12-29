package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/digitalocean"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/hetzner"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/hostinger"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/server"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/vultr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestServerResource_RestorePreviousIP(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var restores int
	var patchIPs []string
	srvState := &client.Server{
		UUID:           "bbbb0001-0001-4000-8000-000000000001",
		Name:           "my-server",
		IP:             "1.2.3.4",
		Port:           22,
		User:           "root",
		PrivateKeyUUID: "dddd0002-0002-4000-8000-000000000002",
		IsReachable:    true,
		IsUsable:       true,
		Settings: &client.ServerSettings{
			ConcurrentBuilds:                     2,
			DynamicTimeout:                       3600,
			DeploymentQueueLimit:                 25,
			ConnectionTimeout:                    10,
			ServerDiskUsageNotificationThreshold: 80,
			ServerDiskUsageCheckFrequency:        "*/5 * * * *",
			IsTerminalEnabled:                    true,
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(srvState)
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read restore body: %v", err)
		}
		if len(raw) != 0 {
			t.Errorf("restore body = %q, want empty", raw)
		}
		mu.Lock()
		restores++
		srvState.IP = "203.0.113.10"
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("PATCH /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		var update client.UpdateServerInput
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			t.Errorf("decode patch: %v", err)
			http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if update.IP != nil {
			patchIPs = append(patchIPs, *update.IP)
			srvState.IP = *update.IP
		}
		w.Header().Set("Content-Type", "application/json")
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)

	base := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  ip               = "1.2.3.4"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`
	restored := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                 = "my-server"
  ip                   = "1.2.3.4"
  private_key_uuid     = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip  = true
}
`
	moved := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                 = "my-server"
  ip                   = "198.51.100.20"
  private_key_uuid     = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip  = true
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: base,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "1.2.3.4"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "false"),
				),
			},
			{
				Config: restored,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "1.2.3.4"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
				),
			},
			{
				Config: restored,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "203.0.113.10"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
				),
			},
			{
				Config: moved,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "198.51.100.20"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
				),
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if restores != 1 {
		t.Fatalf("restore calls = %d, want 1", restores)
	}
	if len(patchIPs) != 1 || patchIPs[0] != "198.51.100.20" {
		t.Fatalf("patched ips = %v, want [198.51.100.20]", patchIPs)
	}
}

func TestServerResource_RestorePreviousIPOldVersion(t *testing.T) {
	t.Parallel()
	var restores int
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"bbbb0001-0001-4000-8000-000000000001","name":"my-server","ip":"1.2.3.4","port":22,"user":"root","is_reachable":true,"is_usable":true,"settings":{"concurrent_builds":2,"dynamic_timeout":3600,"deployment_queue_limit":25,"connection_timeout":10,"server_disk_usage_notification_threshold":80,"server_disk_usage_check_frequency":"*/5 * * * *","is_terminal_enabled":true}}`))
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		restores++
		http.Error(w, `{"message":"missing"}`, http.StatusNotFound)
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"uuid":"bbbb0001-0001-4000-8000-000000000001","name":"my-server","ip":"1.2.3.4","port":22,"user":"root","is_reachable":true,"is_usable":true,"settings":{"concurrent_builds":2,"dynamic_timeout":3600,"deployment_queue_limit":25,"connection_timeout":10,"server_disk_usage_notification_threshold":80,"server_disk_usage_check_frequency":"*/5 * * * *","is_terminal_enabled":true}}`))
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.13"))
	t.Cleanup(srv.Close)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  ip               = "1.2.3.4"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`,
			},
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                 = "my-server"
  ip                   = "1.2.3.4"
  private_key_uuid     = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip  = true
}
`,
				ExpectError: regexp.MustCompile(`Tag v4\.7\.13\s+does not have this route`),
			},
		},
	})
	if restores != 0 {
		t.Fatalf("restore calls = %d, want 0", restores)
	}
}

func TestServerResource_RestorePreviousIPOnCreate(t *testing.T) {
	t.Parallel()
	var creates int
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		creates++
		http.Error(w, `{"message":"should not create"}`, http.StatusInternalServerError)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                 = "my-server"
  ip                   = "1.2.3.4"
  private_key_uuid     = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip  = true
}
`,
				ExpectError: regexp.MustCompile(`server that already exists`),
			},
		},
	})
	if creates != 0 {
		t.Fatalf("create calls = %d, want 0", creates)
	}
}

func TestServerResource_RestorePreviousIPUnprocessable(t *testing.T) {
	t.Parallel()
	const coolifyMessage = "The previous IP address cannot be restored. Set the IP address manually."
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"bbbb0001-0001-4000-8000-000000000001","name":"my-server","ip":"10.0.0.1","port":22,"user":"root","is_reachable":true,"is_usable":true,"settings":{"concurrent_builds":2,"dynamic_timeout":3600,"deployment_queue_limit":25,"connection_timeout":10,"server_disk_usage_notification_threshold":80,"server_disk_usage_check_frequency":"*/5 * * * *","is_terminal_enabled":true}}`))
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"` + coolifyMessage + `"}`))
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"uuid":"bbbb0001-0001-4000-8000-000000000001","name":"my-server","ip":"10.0.0.1","port":22,"user":"root","is_reachable":true,"is_usable":true,"settings":{"concurrent_builds":2,"dynamic_timeout":3600,"deployment_queue_limit":25,"connection_timeout":10,"server_disk_usage_notification_threshold":80,"server_disk_usage_check_frequency":"*/5 * * * *","is_terminal_enabled":true}}`))
	})
	mux.HandleFunc("PATCH /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"uuid":"bbbb0001-0001-4000-8000-000000000001","name":"my-server","ip":"10.0.0.1","port":22,"user":"root","is_reachable":true,"is_usable":true,"settings":{"concurrent_builds":2,"dynamic_timeout":3600,"deployment_queue_limit":25,"connection_timeout":10,"server_disk_usage_notification_threshold":80,"server_disk_usage_check_frequency":"*/5 * * * *","is_terminal_enabled":true}}`))
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  ip               = "10.0.0.1"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`,
			},
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                 = "my-server"
  ip                   = "10.0.0.1"
  private_key_uuid     = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip  = true
}
`,
				ExpectError: regexp.MustCompile(`cannot be restored`),
			},
		},
	})
}

func TestServerResource_RestorePreviousIPRearm(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var restores int
	var patches []map[string]json.RawMessage
	srvState := restoreServerState("1.2.3.4")

	mux := restoreServerMux(t, &mu, srvState, &restores, func(body map[string]json.RawMessage) {
		mu.Lock()
		patches = append(patches, body)
		mu.Unlock()
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)

	off := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  ip               = "1.2.3.4"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`
	disabled := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                = "my-server"
  ip                  = "1.2.3.4"
  private_key_uuid    = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip = false
}
`
	on := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                = "my-server"
  ip                  = "1.2.3.4"
  private_key_uuid    = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip = true
}
`
	again := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                = "my-server"
  description         = "again"
  ip                  = "1.2.3.4"
  private_key_uuid    = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip = true
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: off},
			{Config: on},
			{
				Config: on,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "203.0.113.10"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
				),
			},
			{
				Config: disabled,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "203.0.113.10"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "false"),
				),
			},
			{
				Config: again,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "203.0.113.10"),
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
					resource.TestCheckResourceAttr("coolify_server.test", "description", "again"),
				),
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if restores != 2 {
		t.Fatalf("restore calls = %d, want 2", restores)
	}
	sawDescription := false
	for i, body := range patches {
		if _, ok := body["ip"]; ok {
			t.Fatalf("PATCH %d included ip: %s", i, body["ip"])
		}
		if _, ok := body["description"]; ok {
			sawDescription = true
		}
	}
	if !sawDescription {
		t.Fatal("re-arm apply did not PATCH description")
	}
}

func TestServerResource_RestorePreviousIPFollowUpAddress(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var calls []recordedCall
	srvState := restoreServerState("1.2.3.4")
	mux := http.NewServeMux()
	record := func(r *http.Request, body []byte) {
		mu.Lock()
		calls = append(calls, recordedCall{method: r.Method, path: r.URL.Path, body: append([]byte(nil), body...)})
		mu.Unlock()
	}
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		record(r, raw)
		var created client.CreateServerInput
		_ = json.Unmarshal(raw, &created)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		mu.Lock()
		defer mu.Unlock()
		if created.Description != "" {
			srvState.Description = created.Description
		}
		_ = json.NewEncoder(w).Encode(srvState)
	})
	mux.HandleFunc("PATCH /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		record(r, raw)
		var update client.UpdateServerInput
		if err := json.Unmarshal(raw, &update); err != nil {
			t.Errorf("decode patch: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		if update.IP != nil {
			srvState.IP = *update.IP
		}
		if update.Description != nil {
			srvState.Description = *update.Description
		}
		w.Header().Set("Content-Type", "application/json")
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		record(r, raw)
		mu.Lock()
		srvState.IP = "203.0.113.10"
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  description      = "before"
  ip               = "1.2.3.4"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`,
			},
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                = "my-server"
  description         = "after"
  ip                  = "198.51.100.20"
  private_key_uuid    = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip = true
}
`,
				Check: resource.TestCheckResourceAttr("coolify_server.test", "ip", "198.51.100.20"),
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	var restoreAt = -1
	for i, call := range calls {
		if call.method == http.MethodPost && call.path == "/api/v1/servers/bbbb0001-0001-4000-8000-000000000001/previous-ip/restore" {
			restoreAt = i
			if len(call.body) != 0 {
				t.Fatalf("restore body = %q, want empty", call.body)
			}
			break
		}
	}
	if restoreAt < 1 {
		t.Fatalf("restore POST missing or first, calls = %#v", calls)
	}
	before := calls[restoreAt-1]
	if before.method != http.MethodPatch {
		t.Fatalf("call before restore = %s %s, want PATCH", before.method, before.path)
	}
	beforeFields := decodeObject(t, before.body)
	if _, ok := beforeFields["ip"]; ok {
		t.Fatalf("PATCH before restore included ip: %s", beforeFields["ip"])
	}
	if _, ok := beforeFields["description"]; !ok {
		t.Fatalf("PATCH before restore = %s, want description", before.body)
	}
	var followUp bool
	for _, call := range calls[restoreAt+1:] {
		if call.method != http.MethodPatch {
			continue
		}
		fields := decodeObject(t, call.body)
		raw, ok := fields["ip"]
		if !ok {
			continue
		}
		if string(raw) != `"198.51.100.20"` {
			t.Fatalf("follow-up ip = %s, want 198.51.100.20", raw)
		}
		followUp = true
	}
	if !followUp {
		t.Fatal("no PATCH after the restore sent the configured ip")
	}
}

func TestServerResource_RestorePreviousIPPersistsFlagWhenReadFails(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var restores int
	blockGets := false
	srvState := restoreServerState("1.2.3.4")
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(srvState)
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		restores++
		blockGets = true
		srvState.IP = "203.0.113.10"
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		blocked := blockGets
		mu.Unlock()
		if blocked {
			http.Error(w, `{"message":"unavailable"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(acctest.WithVersionEndpointVersion(mux, "4.7.14"))
	t.Cleanup(srv.Close)
	on := acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name                = "my-server"
  ip                  = "1.2.3.4"
  private_key_uuid    = "dddd0002-0002-4000-8000-000000000002"
  restore_previous_ip = true
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
resource "coolify_server" "test" {
  name             = "my-server"
  ip               = "1.2.3.4"
  private_key_uuid = "dddd0002-0002-4000-8000-000000000002"
}
`,
			},
			{
				Config:      on,
				ExpectError: regexp.MustCompile(`Error reading server after update`),
			},
			{
				PreConfig: func() {
					mu.Lock()
					blockGets = false
					mu.Unlock()
				},
				Config: on,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("coolify_server.test", "restore_previous_ip", "true"),
					resource.TestCheckResourceAttr("coolify_server.test", "ip", "203.0.113.10"),
				),
			},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if restores != 1 {
		t.Fatalf("restore calls = %d, want 1 after the failed read", restores)
	}
}

func TestRestorePreviousIPNotOnCloudServers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	common := server.CommonServerAttrs(ctx, nil)
	if _, ok := common["restore_previous_ip"]; ok {
		t.Fatal("CommonServerAttrs includes restore_previous_ip")
	}
	var own fwresource.SchemaResponse
	server.NewResource().Schema(ctx, fwresource.SchemaRequest{}, &own)
	if _, ok := own.Schema.Attributes["restore_previous_ip"]; !ok {
		t.Fatal("coolify_server is missing restore_previous_ip")
	}
	for _, r := range []fwresource.Resource{
		hetzner.NewResource(),
		digitalocean.NewResource(),
		vultr.NewResource(),
		hostinger.NewResource(),
	} {
		var resp fwresource.SchemaResponse
		r.Schema(ctx, fwresource.SchemaRequest{}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("%T schema: %v", r, resp.Diagnostics)
		}
		if _, ok := resp.Schema.Attributes["restore_previous_ip"]; ok {
			t.Fatalf("%T includes restore_previous_ip", r)
		}
	}
}

type recordedCall struct {
	method string
	path   string
	body   []byte
}

func decodeObject(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return fields
}

func restoreServerState(ip string) *client.Server {
	return &client.Server{
		UUID:           "bbbb0001-0001-4000-8000-000000000001",
		Name:           "my-server",
		IP:             ip,
		Port:           22,
		User:           "root",
		PrivateKeyUUID: "dddd0002-0002-4000-8000-000000000002",
		IsReachable:    true,
		IsUsable:       true,
		Settings: &client.ServerSettings{
			ConcurrentBuilds:                     2,
			DynamicTimeout:                       3600,
			DeploymentQueueLimit:                 25,
			ConnectionTimeout:                    10,
			ServerDiskUsageNotificationThreshold: 80,
			ServerDiskUsageCheckFrequency:        "*/5 * * * *",
			IsTerminalEnabled:                    true,
		},
	}
}

func restoreServerMux(t *testing.T, mu *sync.Mutex, srvState *client.Server, restores *int, onPatch func(map[string]json.RawMessage)) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(srvState)
	})
	mux.HandleFunc("POST /api/v1/servers/{uuid}/previous-ip/restore", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if len(raw) != 0 {
			t.Errorf("restore body = %q, want empty", raw)
		}
		mu.Lock()
		*restores++
		srvState.IP = "203.0.113.10"
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
	})
	mux.HandleFunc("GET /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("PATCH /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		fields := map[string]json.RawMessage{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Errorf("decode patch: %v", err)
		}
		if onPatch != nil {
			onPatch(fields)
		}
		var update client.UpdateServerInput
		_ = json.Unmarshal(raw, &update)
		mu.Lock()
		defer mu.Unlock()
		if update.Description != nil {
			srvState.Description = *update.Description
		}
		if update.IP != nil {
			srvState.IP = *update.IP
		}
		w.Header().Set("Content-Type", "application/json")
		copied := *srvState
		copied.PrivateKeyUUID = ""
		_ = json.NewEncoder(w).Encode(&copied)
	})
	mux.HandleFunc("DELETE /api/v1/servers/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

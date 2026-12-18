package privatekey_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/acctest"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestPrivateKeyDataSource(t *testing.T) {
	t.Parallel()
	key := &client.PrivateKey{
		UUID:         "cccc0003-0003-4000-8000-000000000001",
		Name:         "data-source-key",
		Description:  "A key for testing",
		PrivateKey:   "ssh-ed25519 AAAA-ds-test",
		PublicKey:    "ssh-ed25519 AAAA-ds-public",
		Fingerprint:  "SHA256:data-source-fingerprint",
		IsGitRelated: true,
	}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/security/keys/") {
			uuid := strings.TrimPrefix(r.URL.Path, "/api/v1/security/keys/")
			if uuid == key.UUID {
				json.NewEncoder(w).Encode(key)
				return
			}
		}
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_private_key" "test" {
  uuid = "cccc0003-0003-4000-8000-000000000001"
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "uuid", "cccc0003-0003-4000-8000-000000000001"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "name", "data-source-key"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "description", "A key for testing"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "private_key", "ssh-ed25519 AAAA-ds-test"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "public_key", "ssh-ed25519 AAAA-ds-public"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "fingerprint", "SHA256:data-source-fingerprint"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "is_git_related", "true"),
				),
			},
		},
	})
}

func TestPrivateKeyDataSource_HiddenPrivateKey(t *testing.T) {
	t.Parallel()
	key := &client.PrivateKey{
		UUID:         "cccc0003-0003-4000-8000-000000000002",
		Name:         "hidden-key",
		Description:  "Hidden without sensitive permission",
		PrivateKey:   "",
		PublicKey:    "ssh-ed25519 AAAA-hidden-public",
		Fingerprint:  "SHA256:hidden-fingerprint",
		IsGitRelated: true,
	}

	srv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/security/keys/") {
			uuid := strings.TrimPrefix(r.URL.Path, "/api/v1/security/keys/")
			if uuid == key.UUID {
				json.NewEncoder(w).Encode(key)
				return
			}
		}
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(srv.URL) + `
data "coolify_private_key" "test" {
  uuid = "cccc0003-0003-4000-8000-000000000002"
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "uuid", "cccc0003-0003-4000-8000-000000000002"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "name", "hidden-key"),
					resource.TestCheckNoResourceAttr("data.coolify_private_key.test", "private_key"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "public_key", "ssh-ed25519 AAAA-hidden-public"),
					resource.TestCheckResourceAttr("data.coolify_private_key.test", "fingerprint", "SHA256:hidden-fingerprint"),
				),
			},
		},
	})
}

func TestPrivateKeyDataSource_NotFound(t *testing.T) {
	t.Parallel()
	mockSrv := httptest.NewServer(acctest.WithVersionEndpoint(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	})))
	defer mockSrv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderBlockForURL(mockSrv.URL) + `
data "coolify_private_key" "test" {
  uuid = "00000000-0000-4000-8000-000000000000"
}`,
				ExpectError: regexp.MustCompile(`Error reading private key`),
			},
		},
	})
}

func TestPrivateKeyDataSource_UnknownSkipsRead(t *testing.T) {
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

data "coolify_private_key" "test" {
  uuid = terraform_data.ref.output
}`,
		}},
	})
	if called.Load() {
		t.Fatalf("API requested while argument is unknown")
	}
}

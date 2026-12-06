package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecApplication_BodyAndPath(t *testing.T) {
	t.Parallel()
	var gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"exit_code":0,"stdout":"ok","stderr":""}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	timeout := int64(3)
	container := "app-web"
	got, err := c.ExecApplication(context.Background(), "app-1", ApplicationExecInput{
		Command: "true", Timeout: &timeout, Container: &container,
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/applications/app-1/exec", gotPath)
	assert.Contains(t, gotBody, `"command":"true"`)
	assert.Contains(t, gotBody, `"timeout":3`)
	assert.Contains(t, gotBody, `"container":"app-web"`)
	assert.NotContains(t, gotBody, "pull_request_id")
	assert.Equal(t, 0, got.ExitCode)
	assert.Equal(t, "ok", got.Stdout)
}

func TestExecServer_OmitsTimeout(t *testing.T) {
	t.Parallel()
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/servers/srv-1/exec", r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"exit_code":1,"stdout":"","stderr":"no"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0"
	got, err := c.ExecServer(context.Background(), "srv-1", ServerExecInput{Command: "false"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"command":"false"}`, gotBody)
	assert.Equal(t, 1, got.ExitCode)
	assert.Equal(t, "no", got.Stderr)
}

func TestApproveAndDestinationDeploy(t *testing.T) {
	t.Parallel()
	var paths []string
	var force string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/api/v1/applications/app-1/previews/12/approve" {
			assert.JSONEq(t, `{"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, string(b))
			_, _ = w.Write([]byte(`{"message":"Commit approved. Preview deployment queued.","deployment_uuid":"dep-1"}`))
			return
		}
		force = string(b)
		_, _ = w.Write([]byte(`{"message":"Deployment request queued.","deployment_uuid":"dep-2"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	approved, err := c.ApproveApplicationPreview(context.Background(), "app-1", 12, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	require.NoError(t, err)
	assert.Equal(t, "dep-1", *approved.DeploymentUUID)
	on := true
	deployed, err := c.DeployApplicationDestination(context.Background(), "app-1", "dest-1", DestinationDeployInput{Force: &on})
	require.NoError(t, err)
	assert.Equal(t, "dep-2", deployed.DeploymentUUID)
	assert.JSONEq(t, `{"force":true}`, force)
	assert.Equal(t, []string{
		"/api/v1/applications/app-1/previews/12/approve",
		"/api/v1/applications/app-1/destinations/dest-1/deploy",
	}, paths)
}

func TestUploadStaticArchive_Multipart(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/applications/archive/uploads", r.URL.Path)
		require.NoError(t, r.ParseMultipartForm(1<<20))
		assert.Equal(t, "11111111-1111-4111-8111-111111111111", r.FormValue("upload_id"))
		assert.Equal(t, "app-1", r.FormValue("application_uuid"))
		f, hdr, err := r.FormFile("file")
		require.NoError(t, err)
		defer f.Close()
		assert.Equal(t, "site.tar.gz", hdr.Filename)
		body, _ := io.ReadAll(f)
		assert.Equal(t, "tar-bytes", string(body))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"upload_id":"11111111-1111-4111-8111-111111111111","size":9,"sha":"abc"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	got, err := c.UploadStaticArchive(context.Background(), "11111111-1111-4111-8111-111111111111", "app-1", "site.tar.gz", bytes.NewReader([]byte("tar-bytes")))
	require.NoError(t, err)
	assert.Equal(t, int64(9), got.Size)
	assert.Equal(t, "abc", got.SHA)
}

func TestCreateStaticArchive_SendsUploadID(t *testing.T) {
	t.Parallel()
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"app-9","domains":"https://example.com","deployment_uuid":"dep-9"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	spa := true
	created, err := c.CreateStaticArchiveApplication(context.Background(), CreateStaticArchiveInput{
		ProjectUUID: "proj-1", ServerUUID: "srv-1", EnvironmentName: "production",
		Name: "docs", IsSPA: &spa, UploadID: "11111111-1111-4111-8111-111111111111",
	})
	require.NoError(t, err)
	assert.Equal(t, "app-9", created.UUID)
	assert.Contains(t, got, `"upload_id":"11111111-1111-4111-8111-111111111111"`)
	assert.Contains(t, got, `"is_spa":true`)
	assert.NotContains(t, got, "autogenerate_domain")
}

func TestCreateStaticArchive_ResolvesDestination(t *testing.T) {
	t.Parallel()
	var attempts int
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/servers/{uuid}/destinations", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]Destination{{UUID: "dest-archive-1", Network: "coolify", Type: "standalone"}})
	})
	mux.HandleFunc("POST /api/v1/applications/archive", func(w http.ResponseWriter, r *http.Request) {
		attempts++
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		if attempts == 1 {
			http.Error(w, `{"message":"Server has multiple destinations and you do not set destination_uuid."}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(StaticArchiveApplication{UUID: "app-archive-1"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	created, err := c.CreateStaticArchiveApplication(context.Background(), CreateStaticArchiveInput{
		ProjectUUID: "p", ServerUUID: "s", EnvironmentName: "production", Name: "docs",
	})
	require.NoError(t, err)
	assert.Equal(t, "app-archive-1", created.UUID)
	assert.Equal(t, 2, attempts)
	assert.Equal(t, "dest-archive-1", gotBody["destination_uuid"])
}

func TestCreateStaticArchive_ResolveDestinationFails(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/servers/{uuid}/destinations", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]Destination{})
	})
	mux.HandleFunc("POST /api/v1/applications/archive", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Server has multiple destinations and you do not set destination_uuid."}`, http.StatusBadRequest)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	_, err := c.CreateStaticArchiveApplication(context.Background(), CreateStaticArchiveInput{
		ProjectUUID: "p", ServerUUID: "s", EnvironmentName: "production",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Coolify requires destination_uuid (multiple destinations) but none could be resolved")
}

func TestCoolify48Actions_RejectedBelow48(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.7.10"
	_, err := c.ExecServer(context.Background(), "srv-1", ServerExecInput{Command: "true"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "added in Coolify v4.8.0")
	_, err = c.CreateStaticArchiveApplication(context.Background(), CreateStaticArchiveInput{ProjectUUID: "p", ServerUUID: "s"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "added in Coolify v4.8.0")
}

func TestPrepareStaticArchiveS3_OmitsEmptyApplication(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		assert.Empty(t, b)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"upload_id":"u","url":"https://example.com/put","headers":{"Content-Type":"application/octet-stream"},"expires_at":"t"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0"
	got, err := c.PrepareStaticArchiveS3(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/put", got.URL)
	assert.Equal(t, "application/octet-stream", got.Headers["Content-Type"])
}

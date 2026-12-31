package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListApplicationFileStorages_NotFound(t *testing.T) {
	t.Parallel()
	const appUUID = "cccc0001-0001-4000-8000-000000000001"
	wantPath := "/api/v1/applications/" + appUUID + "/storages"
	var gotPath, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		http.Error(w, `{"message":"Application not found."}`, http.StatusNotFound)
	}))
	defer srv.Close()

	c := New(srv.URL, "test-token")
	_, err := c.ListApplicationFileStorages(context.Background(), appUUID)
	require.Error(t, err)
	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, wantPath, gotPath)
	assert.True(t, IsNotFound(err))
}

func TestCreateDirectoryMount_RequiresCreated(t *testing.T) {
	t.Parallel()
	const appUUID = "cccc0001-0001-4000-8000-000000000001"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/applications/"+appUUID+"/storages", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"uuid": "dddd0001-0001-4000-8000-000000000001"})
	}))
	defer srv.Close()

	c := New(srv.URL, "test-token")
	_, err := c.CreateDirectoryMount(context.Background(), appUUID, CreateDirectoryMountInput{
		Type:        "file",
		IsDirectory: true,
		FsPath:      "/srv/acme/assets",
		MountPath:   "/app/assets",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected status 201")
	assert.Contains(t, err.Error(), "got 200")
	assert.False(t, IsNotFound(err))
}

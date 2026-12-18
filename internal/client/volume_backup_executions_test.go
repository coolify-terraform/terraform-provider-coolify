package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func versionedClient(ver string) *Client {
	c := New("http://example.invalid", "t")
	c.CoolifyVersion = ver
	return c
}

func TestListVolumeBackupExecutions_Page(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "app-1", r.PathValue("app"))
		assert.Equal(t, "stor-1", r.PathValue("storage"))
		assert.Empty(t, r.URL.Query().Get("page"))
		assert.Equal(t, "20", r.URL.Query().Get("per_page"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"uuid":"sched-1","storage_uuid":"stor-1","message_included":false,
			"page":1,"per_page":20,"total":2,
			"executions":[
				{"uuid":"run-2","status":"success","size":null,"filename":"b.tar","s3_uploaded":null,"local_storage_deleted":false,"s3_storage_deleted":false,"created_at":"2026-12-16T02:00:00Z","finished_at":"2026-12-16T02:01:00Z"},
				{"uuid":"run-1","status":"failed","size":4,"filename":null,"s3_uploaded":true,"local_storage_deleted":true,"s3_storage_deleted":false,"created_at":"2026-12-16T01:00:00Z","finished_at":null}
			]
		}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := versionedClient("4.7.11")
	c.BaseURL = srv.URL
	per := int64(20)
	got, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", nil, &per)
	require.NoError(t, err)
	assert.Equal(t, int64(2), got.Total)
	require.Len(t, got.Executions, 2)
	assert.Equal(t, "run-2", got.Executions[0].UUID)
	assert.Nil(t, got.Executions[0].Size)
	assert.Nil(t, got.Executions[0].Message)
	assert.NotNil(t, got.Executions[1].Size)
	assert.Equal(t, int64(4), *got.Executions[1].Size)
}

func TestListVolumeBackupExecutions_NotFoundBodies(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		body     string
		missing  bool
		contains string
	}{
		{name: "resource", body: `{"message":"Resource not found."}`, missing: true, contains: "Resource not found."},
		{name: "storage", body: `{"message":"Storage not found."}`, missing: true, contains: "Storage not found."},
		{name: "schedule", body: `{"message":"Storage backup schedule not found."}`, missing: true, contains: "Storage backup schedule not found."},
		{name: "plain", body: `{"message":"Not found."}`, contains: "does not serve"},
		{name: "empty", body: ``, contains: "does not serve"},
		{name: "html", body: `<html>missing</html>`, contains: "does not serve"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(tt.body))
			})
			srv := httptest.NewServer(mux)
			defer srv.Close()
			c := versionedClient("4.7.11")
			c.BaseURL = srv.URL
			_, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", nil, nil)
			require.Error(t, err)
			assert.Equal(t, tt.missing, IsNotFound(err))
			assert.Contains(t, err.Error(), tt.contains)
			if !tt.missing {
				assert.NotContains(t, err.Error(), "resource not found")
			}
		})
	}
}

func TestListVolumeBackupExecutions_PreviewCallsGET(t *testing.T) {
	t.Parallel()
	versions := []string{
		"4.8.0",
		"4.8.0-rc.1",
		"4.8.0-rc.2",
		"4.8.0-rc.1.20261216.1",
	}
	for _, ver := range versions {
		t.Run(ver, func(t *testing.T) {
			t.Parallel()
			called := false
			mux := http.NewServeMux()
			mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, r *http.Request) {
				called = true
				assert.Equal(t, "app-1", r.PathValue("app"))
				assert.Equal(t, "stor-1", r.PathValue("storage"))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"uuid":"sched-1","storage_uuid":"stor-1","message_included":true,
					"page":1,"per_page":50,"total":1,
					"executions":[
						{"uuid":"run-1","status":"success","size":9,"filename":"a.tar","s3_uploaded":false,"local_storage_deleted":false,"s3_storage_deleted":false,"created_at":"2026-12-16T02:00:00Z","finished_at":"2026-12-16T02:01:00Z","message":"ok"}
					]
				}`))
			})
			srv := httptest.NewServer(mux)
			defer srv.Close()
			c := versionedClient(ver)
			c.BaseURL = srv.URL
			got, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", nil, nil)
			require.NoError(t, err)
			assert.True(t, called)
			assert.Equal(t, "sched-1", got.UUID)
			assert.True(t, got.MessageIncluded)
			require.Len(t, got.Executions, 1)
			assert.Equal(t, "run-1", got.Executions[0].UUID)
			require.NotNil(t, got.Executions[0].Size)
			assert.Equal(t, int64(9), *got.Executions[0].Size)
			require.NotNil(t, got.Executions[0].Message)
			assert.Equal(t, "ok", *got.Executions[0].Message)
		})
	}
}

func TestListVolumeBackupExecutions_PreviewController404(t *testing.T) {
	t.Parallel()
	versions := []string{"4.8.0-rc.1", "4.8.0-rc.2"}
	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "resource", body: `{"message":"Resource not found."}`, want: "Resource not found."},
		{name: "storage", body: `{"message":"Storage not found."}`, want: "Storage not found."},
		{name: "schedule", body: `{"message":"Storage backup schedule not found."}`, want: "Storage backup schedule not found."},
	}
	for _, ver := range versions {
		for _, tt := range cases {
			t.Run(ver+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				called := false
				mux := http.NewServeMux()
				mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, _ *http.Request) {
					called = true
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(tt.body))
				})
				srv := httptest.NewServer(mux)
				defer srv.Close()
				c := versionedClient(ver)
				c.BaseURL = srv.URL
				_, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", nil, nil)
				require.Error(t, err)
				assert.True(t, called)
				assert.True(t, IsNotFound(err))
				assert.Contains(t, err.Error(), tt.want)
				assert.NotContains(t, err.Error(), "does not serve")
			})
		}
	}
}

func TestListVolumeBackupExecutions_PreviewUnmatched404(t *testing.T) {
	t.Parallel()
	versions := []string{"4.8.0-rc.1", "4.8.0-rc.2"}
	cases := []struct {
		name string
		body string
	}{
		{name: "plain", body: `{"message":"Not found."}`},
		{name: "empty", body: ``},
		{name: "html", body: `<html>missing</html>`},
	}
	for _, ver := range versions {
		for _, tt := range cases {
			t.Run(ver+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				called := false
				mux := http.NewServeMux()
				mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, _ *http.Request) {
					called = true
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(tt.body))
				})
				srv := httptest.NewServer(mux)
				defer srv.Close()
				c := versionedClient(ver)
				c.BaseURL = srv.URL
				_, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", nil, nil)
				require.Error(t, err)
				assert.True(t, called)
				assert.Contains(t, err.Error(), "does not serve")
				assert.Contains(t, err.Error(), "GET /api/v1/applications/app-1/storages/stor-1/backups/executions")
				assert.False(t, IsNotFound(err))
			})
		}
	}
}

func TestListVolumeBackupExecutions_InvalidPage(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/applications/{app}/storages/{storage}/backups/executions", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Validation failed."}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := versionedClient("4.7.11")
	c.BaseURL = srv.URL
	page := int64(0)
	_, err := c.ListVolumeBackupExecutions(context.Background(), "applications", "app-1", "stor-1", &page, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "422")
	assert.NotContains(t, err.Error(), "decoding")
}

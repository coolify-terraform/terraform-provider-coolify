package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSupportsRestorePreviousIP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		version string
		want    bool
	}{
		{version: "4.7.13", want: false},
		{version: "v4.7.13", want: false},
		{version: "4.7.13.20261229.1", want: true},
		{version: "v4.7.13.20261229.1", want: true},
		{version: "4.7.12.20261229.1", want: false},
		{version: "4.7.13.20261229", want: false},
		{version: "4.7.14", want: true},
		{version: "v4.7.14", want: true},
		{version: "4.7.14.20270102.3", want: true},
		{version: "4.7.14-rc.1", want: true},
		{version: "4.8.0", want: true},
		{version: "4.8.0-rc.2", want: true},
		{version: "4.7-rc.1", want: false},
		{version: "4.7.0-beta.1", want: false},
		{version: "4.3.0", want: false},
		{version: "", want: true},
	}
	for _, tt := range tests {
		c := &Client{CoolifyVersion: tt.version}
		if got := c.SupportsRestorePreviousIP(); got != tt.want {
			t.Errorf("SupportsRestorePreviousIP(%q) = %v, want %v", tt.version, got, tt.want)
		}
	}
	var nilClient *Client
	if !nilClient.SupportsRestorePreviousIP() {
		t.Error("nil client should assume newest behaviour rather than panic")
	}
}

func TestRestoreServerPreviousIP(t *testing.T) {
	t.Parallel()
	const coolifyMessage = "The previous IP address cannot be restored. Set the IP address manually."

	t.Run("4.7.13 does not call", func(t *testing.T) {
		t.Parallel()
		called := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called++
			http.Error(w, `{"message":"missing"}`, http.StatusNotFound)
		}))
		t.Cleanup(srv.Close)
		c := New(srv.URL, "test-token")
		c.CoolifyVersion = "4.7.13"
		err := c.RestoreServerPreviousIP(context.Background(), "srv-1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "v4.7.14")
		assert.Contains(t, err.Error(), "Tag v4.7.13 does not have this route")
		assert.Equal(t, 0, called)
	})

	t.Run("main channel 4.7.13 date stamp posts the route", func(t *testing.T) {
		t.Parallel()
		var method, path, body string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method = r.Method
			path = r.URL.Path
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
			}
			body = string(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
		}))
		t.Cleanup(srv.Close)
		c := New(srv.URL, "test-token")
		c.CoolifyVersion = "4.7.13.20261229.1"
		require.NoError(t, c.RestoreServerPreviousIP(context.Background(), "srv-1"))
		assert.Equal(t, http.MethodPost, method)
		assert.Equal(t, "/api/v1/servers/srv-1/previous-ip/restore", path)
		assert.Empty(t, body)
	})

	t.Run("4.7.14 posts the route", func(t *testing.T) {
		t.Parallel()
		var method, path, body string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method = r.Method
			path = r.URL.Path
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
			}
			body = string(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"message":"Previous IP address restored. Validation started."}`))
		}))
		t.Cleanup(srv.Close)
		c := New(srv.URL, "test-token")
		c.CoolifyVersion = "4.7.14"
		require.NoError(t, c.RestoreServerPreviousIP(context.Background(), "srv-1"))
		assert.Equal(t, http.MethodPost, method)
		assert.Equal(t, "/api/v1/servers/srv-1/previous-ip/restore", path)
		assert.Empty(t, body)
	})

	t.Run("422 returns the Coolify message", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/v1/servers/srv-1/previous-ip/restore" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"` + coolifyMessage + `"}`))
		}))
		t.Cleanup(srv.Close)
		c := New(srv.URL, "test-token")
		c.CoolifyVersion = "4.7.14-rc.1"
		err := c.RestoreServerPreviousIP(context.Background(), "srv-1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), coolifyMessage)
		assert.NotContains(t, err.Error(), "203.0.113.10")
	})
}

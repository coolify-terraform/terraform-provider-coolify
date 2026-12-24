package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateApplication_StripsCoolify48FieldsBefore48(t *testing.T) {
	t.Parallel()
	var got map[string]any
	var patches int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			w.WriteHeader(http.StatusOK)
			return
		}
		patches++
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"uuid":"app-1"}`))
	}))
	t.Cleanup(srv.Close)

	replicas := int64(2)
	strategy := "round_robin"
	on := true
	buildOpts := "--pull"
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.7.10"
	_, err := c.UpdateApplication(context.Background(), "app-1", UpdateApplicationInput{
		Name:                                  strPtr("web"),
		Replicas:                              &replicas,
		LoadBalancerStrategy:                  &strategy,
		IsPRDeploymentsPublicApprovalRequired: &on,
		CustomDockerBuildOptions:              &buildOpts,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, patches)
	assert.Equal(t, "web", got["name"])
	for _, key := range ApplicationSettingsV48WriteJSONKeys {
		_, ok := got[key]
		assert.Falsef(t, ok, "4.7.10 update sent %s", key)
	}
}

func TestUpdateApplication_SendsCoolify48Fields(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"uuid":"app-1"}`))
	}))
	t.Cleanup(srv.Close)

	replicas := int64(2)
	allow := ""
	buildOpts := "--cache-from type=local"
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	_, err := c.UpdateApplication(context.Background(), "app-1", UpdateApplicationInput{
		Replicas:                 &replicas,
		IPAllowlist:              &allow,
		CustomDockerBuildOptions: &buildOpts,
	})
	require.NoError(t, err)
	assert.Equal(t, float64(2), got["replicas"])
	assert.Equal(t, "", got["ip_allowlist"])
	assert.Equal(t, "--cache-from type=local", got["custom_docker_build_options"])
}

func TestCreateEnvVar_SendsCoolify48Fields(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"env-1"}`))
	}))
	t.Cleanup(srv.Close)

	services := []string{"web"}
	off := false
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	_, err := c.CreateEnvVar(context.Background(), "applications", "app-1", EnvironmentVariable{Key: "A", Value: "b"}, &EnvVarWriteOpts{
		ComposeServices:    &services,
		CopyValueToPreview: &off,
	})
	require.NoError(t, err)
	assert.Equal(t, []any{"web"}, got["compose_services"])
	assert.Equal(t, false, got["copy_value_to_preview"])
}

func TestUpdateEnvVar_OmitsCopyValueToPreview(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	services := []string{"web"}
	on := true
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	err := c.UpdateEnvVar(context.Background(), "applications", "app-1", EnvironmentVariable{Key: "A", Value: "b", UUID: "env-1"}, &EnvVarWriteOpts{
		ComposeServices:    &services,
		CopyValueToPreview: &on,
	})
	require.NoError(t, err)
	assert.Equal(t, []any{"web"}, got["compose_services"])
	_, ok := got["copy_value_to_preview"]
	assert.False(t, ok)
}

func TestCreateEnvVar_StripsCoolify48Before48(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uuid":"env-1"}`))
	}))
	t.Cleanup(srv.Close)

	services := []string{"web"}
	on := true
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.7.10"
	_, err := c.CreateEnvVar(context.Background(), "applications", "app-1", EnvironmentVariable{Key: "A", Value: "b"}, &EnvVarWriteOpts{
		ComposeServices:    &services,
		CopyValueToPreview: &on,
	})
	require.NoError(t, err)
	_, hasServices := got["compose_services"]
	_, hasCopy := got["copy_value_to_preview"]
	assert.False(t, hasServices)
	assert.False(t, hasCopy)
}

func TestClearApplicationSettingsV48LeavesV47Keys(t *testing.T) {
	t.Parallel()
	on := true
	replicas := int64(3)
	buildOpts := "--pull"
	in := UpdateApplicationInput{
		IsImageScanEnabled:       &on,
		Replicas:                 &replicas,
		CustomDockerBuildOptions: &buildOpts,
	}
	in.clearApplicationSettingsV48()
	if in.Replicas != nil || in.CustomDockerBuildOptions != nil {
		t.Fatal("v4.8.0 replicas or custom_docker_build_options was not cleared")
	}
	if in.IsImageScanEnabled == nil || !*in.IsImageScanEnabled {
		t.Fatal("clearApplicationSettingsV48 dropped a v4.7.0 field")
	}
}

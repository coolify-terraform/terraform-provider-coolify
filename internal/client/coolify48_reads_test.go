package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetApplicationMetrics_QueryAndNullSeries(t *testing.T) {
	t.Parallel()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cpu":[[1000,1.5],[2000,2]],"memory":null}`))
	}))
	t.Cleanup(srv.Close)
	minutes := int64(15)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	got, err := c.GetApplicationMetrics(context.Background(), "app-1", MetricQuery{Minutes: &minutes})
	require.NoError(t, err)
	assert.Contains(t, path, "/api/v1/applications/app-1/metrics?")
	assert.Contains(t, path, "minutes=15")
	assert.NotContains(t, path, "from=")
	require.Len(t, got.CPU, 2)
	assert.Equal(t, int64(1000), got.CPU[0].TimestampMS)
	assert.InDelta(t, 1.5, got.CPU[0].Value, 0.001)
	assert.Nil(t, got.Memory)
}

func TestGetServerMetrics_OmitsUnsetTypes(t *testing.T) {
	t.Parallel()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		_, _ = w.Write([]byte(`{"cpu":[],"disk":[[3,4]]}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0"
	got, err := c.GetServerMetrics(context.Background(), "srv-1", MetricQuery{Types: "cpu,disk"})
	require.NoError(t, err)
	assert.Contains(t, path, "types=cpu%2Cdisk")
	assert.Empty(t, got.CPU)
	assert.Nil(t, got.Memory)
	require.Len(t, got.Disk, 1)
	assert.Equal(t, int64(3), got.Disk[0].TimestampMS)
}

func TestGetApplicationTraffic_Disabled(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NotContains(t, r.URL.RawQuery, "range=")
		_, _ = w.Write([]byte(`{"enabled":false,"range":"24h","overview":null,"series":null,"top_paths":null,"breakdowns":null,"attribution":null,"latency_approximate":null,"uniques_approximate":null}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	got, err := c.GetApplicationTraffic(context.Background(), "app-1", "")
	require.NoError(t, err)
	assert.False(t, got.Enabled)
	assert.Equal(t, "24h", got.Range)
	assert.False(t, got.OverviewPresent)
	assert.Empty(t, got.OverviewJSON)
}

func TestGetServiceActivity(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/services/svc-1/activities/9", r.URL.Path)
		_, _ = w.Write([]byte(`{"id":9,"status":"finished","exit_code":0,"output":"ok","created_at":"t1","updated_at":"t2","finished_at":"t2"}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.8.0-rc.1"
	got, err := c.GetServiceActivity(context.Background(), "svc-1", 9)
	require.NoError(t, err)
	assert.Equal(t, "finished", got.Status)
	require.NotNil(t, got.Output)
	assert.Equal(t, "ok", *got.Output)
	require.NotNil(t, got.ExitCode)
	assert.Equal(t, int64(0), *got.ExitCode)
}

func TestCoolify48Reads_RejectedBelow48(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request sent: %s", r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "test-token")
	c.CoolifyVersion = "4.7.10"
	_, err := c.GetDatabaseMetrics(context.Background(), "db-1", MetricQuery{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "added in Coolify v4.8.0")
	_, err = c.GetServiceTraffic(context.Background(), "svc-1", "7d")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "added in Coolify v4.8.0")
}

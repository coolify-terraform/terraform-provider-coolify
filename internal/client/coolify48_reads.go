package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// MetricPoint is one Sentinel sample. TimestampMS is Unix time in milliseconds.
type MetricPoint struct {
	TimestampMS int64
	Value       float64
}

// MetricQuery is the optional window for metrics routes.
// Zero pointers and an empty Types string are omitted from the query.
type MetricQuery struct {
	Minutes *int64
	From    *int64
	To      *int64
	Types   string
}

func (q MetricQuery) encode() string {
	v := url.Values{}
	if q.Minutes != nil {
		v.Set("minutes", strconv.FormatInt(*q.Minutes, 10))
	}
	if q.From != nil {
		v.Set("from", strconv.FormatInt(*q.From, 10))
	}
	if q.To != nil {
		v.Set("to", strconv.FormatInt(*q.To, 10))
	}
	if q.Types != "" {
		v.Set("types", q.Types)
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

// ContainerMetrics is GET /applications/{uuid}/metrics and /databases/{uuid}/metrics.
// A nil slice means the JSON value was null or the key was absent.
type ContainerMetrics struct {
	CPU    []MetricPoint
	Memory []MetricPoint
}

// ServerMetrics is GET /servers/{uuid}/metrics. Absent keys stay nil.
type ServerMetrics struct {
	CPU     []MetricPoint
	Memory  []MetricPoint
	Disk    []MetricPoint
	Network []MetricPoint
	Load    []MetricPoint
}

// TrafficReport is GET /applications/{uuid}/traffic and /services/{uuid}/traffic.
// Nested objects are compact JSON. Null JSON stays an empty string with Present false.
type TrafficReport struct {
	Enabled            bool
	Range              string
	LatencyApproximate *bool
	UniquesApproximate *bool
	OverviewJSON       string
	SeriesJSON         string
	TopPathsJSON       string
	BreakdownsJSON     string
	AttributionJSON    string
	OverviewPresent    bool
	SeriesPresent      bool
	TopPathsPresent    bool
	BreakdownsPresent  bool
	AttributionPresent bool
}

// ServiceActivity is GET /services/{uuid}/activities/{activity_id}.
type ServiceActivity struct {
	ID         int64
	Status     string
	ExitCode   *int64
	Output     *string
	CreatedAt  string
	UpdatedAt  string
	FinishedAt *string
}

func (c *Client) requireCoolify48(feature string) error {
	if c.SupportsCoolify48() {
		return nil
	}
	ver := "unknown"
	if c != nil && c.CoolifyVersion != "" {
		ver = c.CoolifyVersion
	}
	return fmt.Errorf("this Coolify instance (%s) does not accept %s (added in Coolify v4.8.0)", ver, feature)
}

// DecodeMetricSeries parses a Sentinel series. present is false when raw is empty.
// A JSON null is present with a nil slice.
func DecodeMetricSeries(raw json.RawMessage) ([]MetricPoint, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false, nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, true, nil
	}
	var rows [][]float64
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, true, fmt.Errorf("decoding metric series: %w", err)
	}
	points := make([]MetricPoint, len(rows))
	for i, row := range rows {
		if len(row) < 2 {
			return nil, true, fmt.Errorf("metric point %d has %d values", i, len(row))
		}
		points[i] = MetricPoint{TimestampMS: int64(row[0]), Value: row[1]}
	}
	return points, true, nil
}

func (c *Client) GetApplicationMetrics(ctx context.Context, uuid string, q MetricQuery) (*ContainerMetrics, error) {
	return c.getContainerMetrics(ctx, "applications", uuid, q)
}

func (c *Client) GetDatabaseMetrics(ctx context.Context, uuid string, q MetricQuery) (*ContainerMetrics, error) {
	return c.getContainerMetrics(ctx, "databases", uuid, q)
}

func (c *Client) getContainerMetrics(ctx context.Context, parent, uuid string, q MetricQuery) (*ContainerMetrics, error) {
	if err := c.requireCoolify48(parent + " metrics"); err != nil {
		return nil, err
	}
	var raw struct {
		CPU    json.RawMessage `json:"cpu"`
		Memory json.RawMessage `json:"memory"`
	}
	path := fmt.Sprintf("/api/v1/%s/%s/metrics%s", parent, url.PathEscape(uuid), q.encode())
	if err := c.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, fmt.Errorf("getting %s metrics %s: %w", parent, uuid, err)
	}
	cpu, _, err := DecodeMetricSeries(raw.CPU)
	if err != nil {
		return nil, err
	}
	memory, _, err := DecodeMetricSeries(raw.Memory)
	if err != nil {
		return nil, err
	}
	return &ContainerMetrics{CPU: cpu, Memory: memory}, nil
}

func (c *Client) GetServerMetrics(ctx context.Context, uuid string, q MetricQuery) (*ServerMetrics, error) {
	if err := c.requireCoolify48("server metrics"); err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	path := fmt.Sprintf("/api/v1/servers/%s/metrics%s", url.PathEscape(uuid), q.encode())
	if err := c.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, fmt.Errorf("getting server metrics %s: %w", uuid, err)
	}
	out := &ServerMetrics{}
	var err error
	if out.CPU, _, err = DecodeMetricSeries(raw["cpu"]); err != nil {
		return nil, err
	}
	if out.Memory, _, err = DecodeMetricSeries(raw["memory"]); err != nil {
		return nil, err
	}
	if out.Disk, _, err = DecodeMetricSeries(raw["disk"]); err != nil {
		return nil, err
	}
	if out.Network, _, err = DecodeMetricSeries(raw["network"]); err != nil {
		return nil, err
	}
	if out.Load, _, err = DecodeMetricSeries(raw["load"]); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetApplicationTraffic(ctx context.Context, uuid, window string) (*TrafficReport, error) {
	return c.getTraffic(ctx, "applications", uuid, window)
}

func (c *Client) GetServiceTraffic(ctx context.Context, uuid, window string) (*TrafficReport, error) {
	return c.getTraffic(ctx, "services", uuid, window)
}

func (c *Client) getTraffic(ctx context.Context, parent, uuid, window string) (*TrafficReport, error) {
	if err := c.requireCoolify48(parent + " traffic"); err != nil {
		return nil, err
	}
	q := ""
	if window != "" {
		q = "?range=" + url.QueryEscape(window)
	}
	var raw struct {
		Enabled            bool            `json:"enabled"`
		Range              string          `json:"range"`
		LatencyApproximate *bool           `json:"latency_approximate"`
		UniquesApproximate *bool           `json:"uniques_approximate"`
		Overview           json.RawMessage `json:"overview"`
		Series             json.RawMessage `json:"series"`
		TopPaths           json.RawMessage `json:"top_paths"`
		Breakdowns         json.RawMessage `json:"breakdowns"`
		Attribution        json.RawMessage `json:"attribution"`
	}
	path := fmt.Sprintf("/api/v1/%s/%s/traffic%s", parent, url.PathEscape(uuid), q)
	if err := c.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, fmt.Errorf("getting %s traffic %s: %w", parent, uuid, err)
	}
	overview, overviewOK := compactJSON(raw.Overview)
	series, seriesOK := compactJSON(raw.Series)
	paths, pathsOK := compactJSON(raw.TopPaths)
	breakdowns, breakdownsOK := compactJSON(raw.Breakdowns)
	attribution, attributionOK := compactJSON(raw.Attribution)
	return &TrafficReport{
		Enabled:            raw.Enabled,
		Range:              raw.Range,
		LatencyApproximate: raw.LatencyApproximate,
		UniquesApproximate: raw.UniquesApproximate,
		OverviewJSON:       overview,
		SeriesJSON:         series,
		TopPathsJSON:       paths,
		BreakdownsJSON:     breakdowns,
		AttributionJSON:    attribution,
		OverviewPresent:    overviewOK,
		SeriesPresent:      seriesOK,
		TopPathsPresent:    pathsOK,
		BreakdownsPresent:  breakdownsOK,
		AttributionPresent: attributionOK,
	}, nil
}

func compactJSON(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", false
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return string(trimmed), true
	}
	return buf.String(), true
}

func (c *Client) GetServiceActivity(ctx context.Context, uuid string, activityID int64) (*ServiceActivity, error) {
	if err := c.requireCoolify48("service activity"); err != nil {
		return nil, err
	}
	var raw struct {
		ID         int64   `json:"id"`
		Status     string  `json:"status"`
		ExitCode   *int64  `json:"exit_code"`
		Output     *string `json:"output"`
		CreatedAt  string  `json:"created_at"`
		UpdatedAt  string  `json:"updated_at"`
		FinishedAt *string `json:"finished_at"`
	}
	path := fmt.Sprintf("/api/v1/services/%s/activities/%d", url.PathEscape(uuid), activityID)
	if err := c.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, fmt.Errorf("getting service activity %s/%d: %w", uuid, activityID, err)
	}
	return &ServiceActivity{
		ID: raw.ID, Status: raw.Status, ExitCode: raw.ExitCode, Output: raw.Output,
		CreatedAt: raw.CreatedAt, UpdatedAt: raw.UpdatedAt, FinishedAt: raw.FinishedAt,
	}, nil
}

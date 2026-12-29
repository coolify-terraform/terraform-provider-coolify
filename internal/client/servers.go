package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// ServerSettings holds the nested settings returned by the Coolify API
// inside the "settings" key of a Server object.
type ServerSettings struct {
	ConcurrentBuilds                     int    `json:"concurrent_builds"`
	DynamicTimeout                       int    `json:"dynamic_timeout"`
	DeploymentQueueLimit                 int    `json:"deployment_queue_limit"`
	ServerDiskUsageNotificationThreshold int    `json:"server_disk_usage_notification_threshold"`
	ServerDiskUsageCheckFrequency        string `json:"server_disk_usage_check_frequency"`
	ConnectionTimeout                    int    `json:"connection_timeout"`
	WildcardDomain                       string `json:"wildcard_domain,omitempty"`
	IsCloudFlareTunnel                   bool   `json:"is_cloudflare_tunnel"`
	ServerTimezone                       string `json:"server_timezone,omitempty"`
	IsMetricsEnabled                     bool   `json:"is_metrics_enabled"`
	IsTerminalEnabled                    bool   `json:"is_terminal_enabled"`
	IsSentinelEnabled                    bool   `json:"is_sentinel_enabled"`
	SentinelToken                        string `json:"sentinel_token,omitempty"`
	SentinelCustomURL                    string `json:"sentinel_custom_url,omitempty"`
	SentinelMetricsHistoryDays           int    `json:"sentinel_metrics_history_days"`
	SentinelMetricsRefreshRateSeconds    int    `json:"sentinel_metrics_refresh_rate_seconds"`
	SentinelPushIntervalSeconds          int    `json:"sentinel_push_interval_seconds"`
	DockerCleanupFrequency               string `json:"docker_cleanup_frequency,omitempty"`
	DockerCleanupThreshold               int    `json:"docker_cleanup_threshold"`
	ForceDockerCleanup                   bool   `json:"force_docker_cleanup"`
	DeleteUnusedVolumes                  bool   `json:"delete_unused_volumes"`
	DeleteUnusedNetworks                 bool   `json:"delete_unused_networks"`
	GenerateExactLabels                  bool   `json:"generate_exact_labels"`
	IsForceDisabled                      bool   `json:"force_disabled"`
	IsJumpServer                         bool   `json:"is_jump_server"`
	IsSwarmManager                       bool   `json:"is_swarm_manager"`
	IsSwarmWorker                        bool   `json:"is_swarm_worker"`
	IsSentinelDebugEnabled               bool   `json:"is_sentinel_debug_enabled"`
	DisableApplicationImageRetention     bool   `json:"disable_application_image_retention"`
	IsLogdrainAxiomEnabled               bool   `json:"is_logdrain_axiom_enabled"`
	LogdrainAxiomAPIKey                  string `json:"logdrain_axiom_api_key,omitempty"`
	LogdrainAxiomDatasetName             string `json:"logdrain_axiom_dataset_name,omitempty"`
	IsLogdrainCustomEnabled              bool   `json:"is_logdrain_custom_enabled"`
	LogdrainCustomConfig                 string `json:"logdrain_custom_config,omitempty"`
	LogdrainCustomConfigParser           string `json:"logdrain_custom_config_parser,omitempty"`
	// Highlight log drain columns were dropped in Coolify 4.5.1.
	// Pointers so a GET that omits them stays null instead of false.
	IsLogdrainHighlightEnabled *bool  `json:"is_logdrain_highlight_enabled,omitempty"`
	LogdrainHighlightProjectID string `json:"logdrain_highlight_project_id,omitempty"`
	IsLogdrainNewrelicEnabled  bool   `json:"is_logdrain_newrelic_enabled"`
	LogdrainNewrelicBaseURI    string `json:"logdrain_newrelic_base_uri,omitempty"`
	LogdrainNewrelicLicenseKey string `json:"logdrain_newrelic_license_key,omitempty"`
	// Docker/Compose version probes written by Coolify (tip/main; not on public PATCH).
	// Empty on Coolify < tip that lacks the columns; safe omitempty JSON.
	ComposeVersion          string `json:"compose_version,omitempty"`
	ComposeVersionCheckedAt string `json:"compose_version_checked_at,omitempty"`
	DockerVersion           string `json:"docker_version,omitempty"`
	DockerVersionCheckedAt  string `json:"docker_version_checked_at,omitempty"`
	// CPU share for volume-backup compression (Coolify >= v4.3.3).
	// Pointer so older GET payloads without the column stay null, not 0.
	BackupCompressionCPUPercentage *int `json:"backup_compression_cpu_percentage,omitempty"`
	// ServerRole is Coolify >= 4.4 (deployment, build, both). Empty on 4.3.x GET.
	ServerRole string `json:"server_role,omitempty"`
	// ServerDiskUsageNotificationIntervalHours is Coolify 4.4 tip
	// (update_server allow list, 1-720, default 24). Pointer so a 4.3 GET
	// that omits the key stays null.
	ServerDiskUsageNotificationIntervalHours *int `json:"server_disk_usage_notification_interval_hours,omitempty"`
	// GeoIP and traffic columns live on ServerSetting from Coolify 4.4.
	// Writes go through PATCH /servers/{uuid}/sentinel (ServerSentinel),
	// not the server PATCH body. is_traffic_analytics_enabled is GET-only.
	TrafficTopN               *int64 `json:"traffic_topn,omitempty"`
	TrafficSampleThreshold    *int64 `json:"traffic_sample_threshold,omitempty"`
	TrafficRetention1hDays    *int64 `json:"traffic_retention_1h_days,omitempty"`
	TrafficRetention1dDays    *int64 `json:"traffic_retention_1d_days,omitempty"`
	IsGeoIPEnabled            *bool  `json:"is_geoip_enabled,omitempty"`
	GeoIPRefreshDays          *int64 `json:"geoip_refresh_days,omitempty"`
	GeoIPMaxMindLicenseKey    string `json:"geoip_maxmind_license_key,omitempty"`
	IsTrafficAnalyticsEnabled *bool  `json:"is_traffic_analytics_enabled,omitempty"`
	// TrafficIPMode is Coolify >= v4.4.2. Older 4.4 tags reject the key.
	TrafficIPMode string `json:"traffic_ip_mode,omitempty"`
	// SSH host key fingerprints are added to the settings object on GET.
	// Coolify >= v4.7.0. Nil when the instance omits the keys.
	SSHHostKeyFingerprints        []string `json:"ssh_host_key_fingerprints,omitempty"`
	SSHHostKeyPendingFingerprints []string `json:"ssh_host_key_pending_fingerprints,omitempty"`
	// Public IPs used for DNS when Coolify reaches the server privately.
	// Coolify >= v4.7.7. Pointers so a GET that omits the columns stays null.
	PublicIPv4 *string `json:"public_ipv4,omitempty"`
	PublicIPv6 *string `json:"public_ipv6,omitempty"`
}

type Server struct {
	UUID           string `json:"uuid,omitempty"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	IP             string `json:"ip"`
	Port           int    `json:"port,omitempty"`
	User           string `json:"user,omitempty"`
	PrivateKeyUUID string `json:"private_key_uuid,omitempty"`
	IsBuildServer  bool   `json:"is_build_server"`
	ServerRole     string `json:"server_role,omitempty"`
	// IsCoolifyHost is true when the database id is 0. GET hides id and
	// returns this flag instead.
	IsCoolifyHost                 *bool           `json:"is_coolify_host,omitempty"`
	IsReachable                   bool            `json:"is_reachable"`
	IsUsable                      bool            `json:"is_usable"`
	DigitalOceanDropletID         *int64          `json:"digitalocean_droplet_id,omitempty"`
	DigitalOceanDropletStatus     string          `json:"digitalocean_droplet_status,omitempty"`
	VultrInstanceID               string          `json:"vultr_instance_id,omitempty"`
	VultrInstanceStatus           string          `json:"vultr_instance_status,omitempty"`
	HostingerVirtualMachineID     *int64          `json:"hostinger_virtual_machine_id,omitempty"`
	HostingerVirtualMachineStatus string          `json:"hostinger_virtual_machine_status,omitempty"`
	ValidationLogs                string          `json:"validation_logs,omitempty"`
	Settings                      *ServerSettings `json:"settings,omitempty"`
}
type CreateServerInput struct {
	Name            string  `json:"name"`
	Description     string  `json:"description,omitempty"`
	IP              string  `json:"ip"`
	Port            int     `json:"port"`
	User            string  `json:"user,omitempty"`
	PrivateKeyUUID  string  `json:"private_key_uuid"`
	IsBuildServer   *bool   `json:"is_build_server,omitempty"`
	ServerRole      *string `json:"server_role,omitempty"`
	InstantValidate *bool   `json:"instant_validate,omitempty"`
	// SSHHostKey is trusted on create. Coolify >= v4.7.0. CreateServer
	// drops it on older instances. Later changes use ResetServerHostKey.
	SSHHostKey *string `json:"ssh_host_key,omitempty"`
}

// UpdateServerInput matches the public server PATCH contract.
// Extended settings returned under ServerSettings are omitted unless they
// appear on ServersController::update_server $allowedFields.
type UpdateServerInput struct {
	Name                                     *string `json:"name,omitempty"`
	Description                              *string `json:"description,omitempty"`
	IP                                       *string `json:"ip,omitempty"`
	Port                                     *int    `json:"port,omitempty"`
	User                                     *string `json:"user,omitempty"`
	PrivateKeyUUID                           *string `json:"private_key_uuid,omitempty"`
	IsBuildServer                            *bool   `json:"is_build_server,omitempty"`
	ServerRole                               *string `json:"server_role,omitempty"`
	InstantValidate                          *bool   `json:"instant_validate,omitempty"`
	IsTerminalEnabled                        *bool   `json:"is_terminal_enabled,omitempty"`
	ConcurrentBuilds                         *int    `json:"concurrent_builds,omitempty"`
	DynamicTimeout                           *int    `json:"dynamic_timeout,omitempty"`
	DeploymentQueueLimit                     *int    `json:"deployment_queue_limit,omitempty"`
	ServerDiskUsageNotificationThreshold     *int    `json:"server_disk_usage_notification_threshold,omitempty"`
	ServerDiskUsageCheckFrequency            *string `json:"server_disk_usage_check_frequency,omitempty"`
	ServerDiskUsageNotificationIntervalHours *int    `json:"server_disk_usage_notification_interval_hours,omitempty"`
	ConnectionTimeout                        *int    `json:"connection_timeout,omitempty"`
	// WildcardDomain, ServerTimezone, and BackupCompressionCPUPercentage
	// are accepted on PATCH from Coolify >= v4.5.1. UpdateServer drops
	// them on older instances.
	WildcardDomain                 *string `json:"wildcard_domain,omitempty"`
	ServerTimezone                 *string `json:"server_timezone,omitempty"`
	BackupCompressionCPUPercentage *int    `json:"backup_compression_cpu_percentage,omitempty"`
	// PublicIPv4 and PublicIPv6 are accepted on PATCH from Coolify >= v4.7.7.
	// A non-nil Null value sends JSON null, which clears the column.
	// UpdateServer drops them on older instances.
	PublicIPv4 *JSONString `json:"public_ipv4,omitempty"`
	PublicIPv6 *JSONString `json:"public_ipv6,omitempty"`
}

// JSONString is one PATCH string that must be able to send JSON null.
// A nil pointer is omitted. Null reports that the key is present and null.
type JSONString struct {
	Null  bool
	Value string
}

// NewJSONString returns a PATCH string value.
func NewJSONString(v string) *JSONString {
	return &JSONString{Value: v}
}

// NewJSONNull returns a PATCH JSON null.
func NewJSONNull() *JSONString {
	return &JSONString{Null: true}
}

// MarshalJSON emits null or a JSON string. The pointer must be non-nil;
// omitempty on the struct field omits a nil pointer.
func (s JSONString) MarshalJSON() ([]byte, error) {
	if s.Null {
		return []byte("null"), nil
	}
	return json.Marshal(s.Value)
}

func (c *Client) ListServers(ctx context.Context) ([]Server, error) {
	var s []Server
	if err := c.do(ctx, http.MethodGet, "/api/v1/servers", nil, &s); err != nil {
		return nil, fmt.Errorf("listing servers: %w", err)
	}
	return s, nil
}

// ResetServerHostKey trusts key, or clears the trusted key when key is nil.
// POST /servers/{uuid}/host-key/reset. Coolify >= v4.7.0. Older instances
// return nil without calling the API.
func (c *Client) ResetServerHostKey(ctx context.Context, uuid string, key *string) error {
	if !c.SupportsCoolify47() {
		return nil
	}
	body := struct {
		SSHHostKey *string `json:"ssh_host_key"`
	}{SSHHostKey: key}
	path := fmt.Sprintf("/api/v1/servers/%s/host-key/reset", url.PathEscape(uuid))
	if err := c.do(ctx, http.MethodPost, path, body, nil); err != nil {
		return fmt.Errorf("resetting SSH host key for server %s: %w", uuid, err)
	}
	return nil
}

func (c *Client) GetServer(ctx context.Context, uuid string) (*Server, error) {
	var s Server
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/servers/%s", url.PathEscape(uuid)), nil, &s); err != nil {
		return nil, fmt.Errorf("getting server %s: %w", uuid, err)
	}
	return &s, nil
}
func (c *Client) CreateServer(ctx context.Context, input CreateServerInput) (*Server, error) {
	input.IsBuildServer, input.ServerRole = applyServerRoleWrite(c, input.IsBuildServer, input.ServerRole)
	if !c.SupportsCoolify47() {
		input.SSHHostKey = nil
	}
	var s Server
	if err := c.doWithStatus(ctx, http.MethodPost, "/api/v1/servers", input, &s, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating server: %w", err)
	}
	return &s, nil
}
func (c *Client) UpdateServer(ctx context.Context, uuid string, input UpdateServerInput) (*Server, error) {
	input.IsBuildServer, input.ServerRole = applyServerRoleWrite(c, input.IsBuildServer, input.ServerRole)
	input.ServerDiskUsageNotificationIntervalHours = applyDiskIntervalWrite(c, input.ServerDiskUsageNotificationIntervalHours)
	if !c.SupportsCoolify451() {
		input.WildcardDomain = nil
		input.ServerTimezone = nil
		input.BackupCompressionCPUPercentage = nil
	}
	if !c.SupportsServerPublicIPs() {
		input.PublicIPv4 = nil
		input.PublicIPv6 = nil
	}
	if jsonObjectEmpty(input) {
		tflog.Debug(ctx, "skipping server update: empty body", map[string]interface{}{"uuid": uuid})
		return &Server{UUID: uuid}, nil
	}
	var s Server
	if err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v1/servers/%s", url.PathEscape(uuid)), input, &s); err != nil {
		return nil, fmt.Errorf("updating server %s: %w", uuid, err)
	}
	return &s, nil
}

// applyServerRoleWrite maps is_build_server vs server_role for the connected
// Coolify version. Coolify >= 4.4 rejects is_build_server (extra-key 422)
// and accepts server_role. Older versions are the reverse.
//
// A true is_build_server becomes server_role=build. A false value becomes
// server_role=both: update_server changes the role only when the key is
// present, so omitting false would leave a build server stuck. Nil is
// omitted. An explicit server_role always wins on 4.4.
func applyServerRoleWrite(c *Client, isBuild *bool, role *string) (*bool, *string) {
	if c == nil || !c.SupportsServerRole() {
		return isBuild, nil
	}
	if role != nil {
		trimmed := strings.TrimSpace(*role)
		if trimmed != "" {
			return nil, &trimmed
		}
	}
	if isBuild == nil {
		return nil, nil
	}
	mapped := "both"
	if *isBuild {
		mapped = "build"
	}
	return nil, &mapped
}

// applyDiskIntervalWrite drops server_disk_usage_notification_interval_hours
// unless the instance is Coolify 4.4 tip. v4.3.23 and v4.4-rc.1 422 the key.
func applyDiskIntervalWrite(c *Client, hours *int) *int {
	if c == nil || c.SupportsCoolify44Tip() {
		return hours
	}
	return nil
}

// DeleteServerOptions selects destroy query flags. Force stays on so a server
// that still has resources can be deleted. RemoveSSHKey asks Coolify >= v4.7.0
// to drop the server's public key from authorized_keys first. Coolify rejects
// that flag when the server still has resources.
//
// RemoveResourcesFromServer nil or true omits the query. Coolify's default is
// true: force delete also removes containers, volumes, and files. A false
// pointer sends remove_resources_from_server=false and requires Coolify >= v4.7.7.
type DeleteServerOptions struct {
	RemoveSSHKey              bool
	RemoveResourcesFromServer *bool
}

func (c *Client) DeleteServer(ctx context.Context, uuid string) error {
	return c.DeleteServerWithOptions(ctx, uuid, DeleteServerOptions{})
}

func (c *Client) DeleteServerWithOptions(ctx context.Context, uuid string, opts DeleteServerOptions) error {
	if err := c.rejectLeaveServerResources(uuid, opts); err != nil {
		return err
	}
	q := url.Values{}
	q.Set("force", "true")
	if opts.RemoveSSHKey {
		q.Set("remove_ssh_key", "true")
	}
	if opts.RemoveResourcesFromServer != nil && !*opts.RemoveResourcesFromServer {
		q.Set("remove_resources_from_server", "false")
	}
	path := fmt.Sprintf("/api/v1/servers/%s?%s", url.PathEscape(uuid), q.Encode())
	if err := c.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return fmt.Errorf("deleting server %s: %w", uuid, err)
	}
	return nil
}

func (c *Client) rejectLeaveServerResources(uuid string, opts DeleteServerOptions) error {
	if opts.RemoveResourcesFromServer == nil || *opts.RemoveResourcesFromServer || c.SupportsResourceDeleteFlags() {
		return nil
	}
	return fmt.Errorf("deleting server %s: remove_resources_from_server requires Coolify >= v%s (this instance is %s)", uuid, minResourceDeleteFlagsVersion, reportedCoolifyVersion(c))
}

// ServerValidation represents the result of a server connectivity check.
type ServerValidation struct {
	Valid   bool   `json:"valid"`
	Message string `json:"message,omitempty"`
}

// RestoreServerPreviousIP puts back the IP Coolify replaced with a placeholder
// and starts validation. POST /servers/{uuid}/previous-ip/restore.
// Coolify >= v4.7.14. The success body is
// {"message":"Previous IP address restored. Validation started."}
// and does not include the address. Tag v4.7.13 does not have the route.
func (c *Client) RestoreServerPreviousIP(ctx context.Context, uuid string) error {
	if c == nil {
		return fmt.Errorf("provider client is not configured")
	}
	if !c.SupportsRestorePreviousIP() {
		return fmt.Errorf("restoring previous IP for server %s: this Coolify instance (%s) does not have POST /servers/{uuid}/previous-ip/restore (added in Coolify v%s). Tag v4.7.13 does not have this route", uuid, reportedCoolifyVersion(c), minRestorePreviousIPVersion)
	}
	path := fmt.Sprintf("/api/v1/servers/%s/previous-ip/restore", url.PathEscape(uuid))
	var body struct {
		Message string `json:"message"`
	}
	if err := c.do(ctx, http.MethodPost, path, nil, &body); err != nil {
		return fmt.Errorf("restoring previous IP for server %s: %w", uuid, err)
	}
	return nil
}

// ValidateServer triggers a connectivity check on the server.
// Coolify requires POST for this endpoint (GET returns 405 post_required).
func (c *Client) ValidateServer(ctx context.Context, uuid string) (*ServerValidation, error) {
	var v ServerValidation
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/servers/%s/validate", url.PathEscape(uuid)), nil, &v); err != nil {
		return nil, fmt.Errorf("validating server %s: %w", uuid, err)
	}
	return &v, nil
}

type ServerResource struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// ListServerResources returns all resources (apps, databases, services) deployed on a server.
func (c *Client) ListServerResources(ctx context.Context, uuid string) ([]ServerResource, error) {
	var r []ServerResource
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/servers/%s/resources", url.PathEscape(uuid)), nil, &r); err != nil {
		return nil, fmt.Errorf("listing server resources %s: %w", uuid, err)
	}
	return r, nil
}

// ValidateResourceOnServer confirms resourceUUID is listed among resources on
// serverUUID. Used for compound import so a wrong server_uuid cannot silently
// survive until replace. kind is a human label for errors (e.g. "application").
// Callers must not invoke this on a nil *Client (Go method receivers on nil
// are allowed only when the method nil-checks first; we do that here).
func (c *Client) ValidateResourceOnServer(ctx context.Context, serverUUID, resourceUUID, kind string) error {
	if c == nil {
		return fmt.Errorf("provider client is not configured")
	}
	resources, err := c.ListServerResources(ctx, serverUUID)
	if err != nil {
		return fmt.Errorf(
			"could not verify that %s %s is deployed on server %s: %w. "+
				"Fix the server_uuid segment of the compound import ID, or import by %s UUID only",
			kind, resourceUUID, serverUUID, err, kind,
		)
	}
	for _, r := range resources {
		if r.UUID == resourceUUID {
			return nil
		}
	}
	return fmt.Errorf(
		"%s %s is not deployed on server %s. "+
			"The compound import ID format is project_uuid:server_uuid:environment_name:%s_uuid; "+
			"a wrong server_uuid is not corrected on Read and can recreate the resource on the wrong server on replace",
		kind, resourceUUID, serverUUID, kind,
	)
}

type ServerDomain struct {
	Domain string `json:"domain"`
	IP     string `json:"ip"`
}

type CreateHetznerServerInput struct {
	Name                   string  `json:"name"`
	CloudProviderTokenUUID string  `json:"cloud_provider_token_uuid"`
	ServerType             string  `json:"server_type"`
	Location               string  `json:"location"`
	Image                  string  `json:"image"`
	PrivateKeyUUID         string  `json:"private_key_uuid"`
	EnableIPv4             *bool   `json:"enable_ipv4,omitempty"`
	EnableIPv6             *bool   `json:"enable_ipv6,omitempty"`
	EnableBackups          *bool   `json:"enable_backups,omitempty"`
	HetznerSSHKeyIDs       []int64 `json:"hetzner_ssh_key_ids,omitempty"`
	HetznerFirewallIDs     []int64 `json:"hetzner_firewall_ids,omitempty"`
	HetznerNetworkIDs      []int64 `json:"hetzner_network_ids,omitempty"`
	CloudInitScript        string  `json:"cloud_init_script,omitempty"`
	InstantValidate        *bool   `json:"instant_validate,omitempty"`
}

func (c *Client) CreateHetznerServer(ctx context.Context, input CreateHetznerServerInput) (*Server, error) {
	if err := c.errIfCloudCatalogUnsupported(); err != nil {
		return nil, err
	}
	var s Server
	if err := c.doWithStatus(ctx, http.MethodPost, "/api/v1/servers/hetzner", input, &s, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating hetzner server: %w", err)
	}
	if s.UUID == "" {
		return nil, fmt.Errorf("creating hetzner server: API returned empty UUID")
	}
	return &s, nil
}

// CreateDigitalOceanServerInput creates a DigitalOcean droplet registered as a Coolify server.
// Requires Coolify >= v4.2.0.
type CreateDigitalOceanServerInput struct {
	Name                   string  `json:"name"`
	CloudProviderTokenUUID string  `json:"cloud_provider_token_uuid"`
	Region                 string  `json:"region"`
	Size                   string  `json:"size"`
	Image                  any     `json:"image"` // string slug or numeric ID
	PrivateKeyUUID         string  `json:"private_key_uuid"`
	EnableIPv6             *bool   `json:"enable_ipv6,omitempty"`
	Monitoring             *bool   `json:"monitoring,omitempty"`
	DigitalOceanSSHKeyIDs  []int64 `json:"digitalocean_ssh_key_ids,omitempty"`
	CloudInitScript        string  `json:"cloud_init_script,omitempty"`
	InstantValidate        *bool   `json:"instant_validate,omitempty"`
}

// CreateDigitalOceanServer provisions a DigitalOcean droplet and registers it with Coolify.
func (c *Client) CreateDigitalOceanServer(ctx context.Context, input CreateDigitalOceanServerInput) (*Server, error) {
	if err := c.errIfCloudCatalogUnsupported(); err != nil {
		return nil, err
	}
	var s Server
	if err := c.doWithStatus(ctx, http.MethodPost, "/api/v1/servers/digitalocean", input, &s, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating digitalocean server: %w", err)
	}
	if s.UUID == "" {
		return nil, fmt.Errorf("creating digitalocean server: API returned empty UUID")
	}
	return &s, nil
}

// CreateVultrServerInput creates a Vultr instance registered as a Coolify server.
// Requires Coolify >= v4.2.0.
type CreateVultrServerInput struct {
	Name                   string   `json:"name"`
	CloudProviderTokenUUID string   `json:"cloud_provider_token_uuid"`
	Region                 string   `json:"region"`
	Plan                   string   `json:"plan"`
	OsID                   int64    `json:"os_id"`
	PrivateKeyUUID         string   `json:"private_key_uuid"`
	EnableIPv6             *bool    `json:"enable_ipv6,omitempty"`
	DisablePublicIPv4      *bool    `json:"disable_public_ipv4,omitempty"`
	VultrSSHKeyIDs         []string `json:"vultr_ssh_key_ids,omitempty"`
	CloudInitScript        string   `json:"cloud_init_script,omitempty"`
	InstantValidate        *bool    `json:"instant_validate,omitempty"`
}

// CreateVultrServer provisions a Vultr instance and registers it with Coolify.
func (c *Client) CreateVultrServer(ctx context.Context, input CreateVultrServerInput) (*Server, error) {
	if err := c.errIfCloudCatalogUnsupported(); err != nil {
		return nil, err
	}
	var s Server
	if err := c.doWithStatus(ctx, http.MethodPost, "/api/v1/servers/vultr", input, &s, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating vultr server: %w", err)
	}
	if s.UUID == "" {
		return nil, fmt.Errorf("creating vultr server: API returned empty UUID")
	}
	return &s, nil
}

// ListServerDomains returns all domains configured on a server.
func (c *Client) ListServerDomains(ctx context.Context, uuid string) ([]ServerDomain, error) {
	var d []ServerDomain
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/servers/%s/domains", url.PathEscape(uuid)), nil, &d); err != nil {
		return nil, fmt.Errorf("listing server domains %s: %w", uuid, err)
	}
	return d, nil
}

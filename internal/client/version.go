package client

import (
	"fmt"
	"strconv"
	"strings"
)

// minApplicationSettingsVersion is the first Coolify release whose application
// endpoints accept ApplicationSetting fields.
//
// Coolify builds the allow list for both create_application and
// update_by_uuid as a literal list ending in
// `...self::APPLICATION_SETTING_FIELDS`. That constant does not exist before
// v4.2.0, so on v4.1.x every settings field falls outside the allow list and
// comes back 422 "This field is not allowed." — and one rejected field aborts
// the entire request, which fails Create and leaves the resource tainted.
const minApplicationSettingsVersion = "4.2.0"

// ApplicationSettingsWriteJSONKeys lists Coolify application PATCH JSON keys
// accepted only on >= v4.2.0 (the v4.2.0 APPLICATION_SETTING_FIELDS set plus
// the two v4.2.0 literals is_preview_deployments_enabled and use_build_secrets).
//
// clearApplicationSettings and the plan-time warning list in the application
// service package must stay aligned with this slice. Prefer this list in tests
// over re-declaring the keys.
//
// Coolify v4.3.0 added more APPLICATION_SETTING_FIELDS and noindex_domains;
// those live in ApplicationSettingsV43WriteJSONKeys.
var ApplicationSettingsWriteJSONKeys = []string{
	"is_preview_deployments_enabled",
	"use_build_secrets",
	"is_git_submodules_enabled",
	"is_git_lfs_enabled",
	"is_git_shallow_clone_enabled",
	"disable_build_cache",
	"inject_build_args_to_dockerfile",
	"include_source_commit_in_build",
	"is_env_sorting_enabled",
	"is_pr_deployments_public_enabled",
	"stop_grace_period",
	"docker_images_to_keep",
	"is_gzip_enabled",
	"is_stripprefix_enabled",
	"is_raw_compose_deployment_enabled",
}

// minApplicationSettingsV43Version is the first Coolify release whose
// application endpoints accept the v4.3.0 APPLICATION_SETTING_FIELDS additions
// (log drain, GPU, consistent container name, custom_internal_name) and
// noindex_domains on the Application model.
const minApplicationSettingsV43Version = "4.3.0"

// ApplicationSettingsV43WriteJSONKeys lists Coolify application PATCH JSON keys
// accepted only on >= v4.3.0. clearApplicationSettingsV43 and the plan-time
// warning list must stay aligned with this slice.
var ApplicationSettingsV43WriteJSONKeys = []string{
	"is_log_drain_enabled",
	"is_gpu_enabled",
	"gpu_driver",
	"gpu_count",
	"gpu_device_ids",
	"gpu_options",
	"is_consistent_container_name_enabled",
	"custom_internal_name",
	"noindex_domains",
	"max_restart_count",
}

// minApplicationSettingsV44Version is Coolify 4.4 tip, which adds
// custom_container_name_prefix to application create/update $allowedFields.
// Tag v4.3.23 and v4.4-rc.1 do not accept the key.
const minApplicationSettingsV44Version = "4.4.0"

// ApplicationSettingsV44WriteJSONKeys lists Coolify application PATCH JSON keys
// accepted only on Coolify >= 4.4 (not v4.4-rc.1).
var ApplicationSettingsV44WriteJSONKeys = []string{
	"custom_container_name_prefix",
}

// ApplicationSettingsV45WriteJSONKeys lists Coolify application PATCH JSON
// keys accepted only on Coolify >= v4.5.0. clearApplicationSettingsV45 drops
// them. dockerfile content updates use the same gate in the dockerfile resource.
var ApplicationSettingsV45WriteJSONKeys = []string{
	"http_basic_auth_hash_algorithm",
	"http_basic_auth_argon2id_memory_cost",
	"http_basic_auth_argon2id_time_cost",
	"http_basic_auth_bcrypt_cost",
	"is_permanent_redirect_enabled",
	"redact_all_env_values_in_logs",
}

// ApplicationSettingsV451WriteJSONKeys lists Coolify application PATCH JSON
// keys accepted only on Coolify >= v4.5.1. v4.5.0 rejects them.
var ApplicationSettingsV451WriteJSONKeys = []string{
	"rolling_update_drain_seconds",
	"include_coolify_default_variables",
	"is_container_label_readonly_enabled",
}

// minCoolify46Version is the first tagged Coolify release that accepts
// git_https_username and git_https_password, and that exposes integration
// token read, update, and delete.
const minCoolify46Version = "4.6.0"

// ApplicationSettingsV46WriteJSONKeys lists Coolify application PATCH JSON
// keys accepted only on Coolify >= v4.6.0. v4.6-rc.1 does not parse as
// 4.6.0 and is withheld.
var ApplicationSettingsV46WriteJSONKeys = []string{
	"git_https_username",
	"git_https_password",
}

// minCoolify47Version is the first tagged Coolify release that accepts the
// v4.7 application settings, gitea_app_uuid updates, SFTP storage, scheduled
// task use_shell, image scanning, and the Resend From fields.
const minCoolify47Version = "4.7.0"

// ApplicationSettingsV47WriteJSONKeys lists application PATCH JSON keys
// accepted only on Coolify >= v4.7.0. v4.7 pre-release strings are withheld.
var ApplicationSettingsV47WriteJSONKeys = []string{
	"include_network_hosts_in_build",
	"is_auto_cancel_queued_deployments_enabled",
	"is_auto_cancel_building_deployments_enabled",
	"is_image_scan_enabled",
	"gitea_app_uuid",
}

// ApplicationSettingsV48WriteJSONKeys lists application PATCH JSON keys
// accepted only on Coolify >= v4.8.0. An empty provider version withholds
// them: SupportsCoolify48 is false when the version is unknown.
var ApplicationSettingsV48WriteJSONKeys = []string{
	"replicas",
	"load_balancer_strategy",
	"is_sticky_session_enabled",
	"sticky_session_cookie_name",
	"sticky_session_max_age",
	"is_pr_deployments_public_approval_required",
	"use_production_values_in_previews",
	"ip_allowlist",
	"custom_docker_build_options",
}

// ApplicationSettingsAheadOfPinWriteJSONKeys are public application write
// keys that exist on Coolify main after tag v4.4.6. That tag and main both
// report version 4.4.6, so a version check cannot tell them apart. Callers
// omit these keys unless the user set the attribute. clearApplicationSettingsV44
// must not strip them.
var ApplicationSettingsAheadOfPinWriteJSONKeys = []string{
	"traefik_certificate_resolver",
}

// SupportsApplicationSettings reports whether the connected instance accepts
// Coolify >= v4.2.0 application write fields (APPLICATION_SETTING_FIELDS plus
// is_preview_deployments_enabled and use_build_secrets, which landed as
// literals on the same endpoints in v4.2.0).
//
// An unknown version (empty CoolifyVersion) reports true: the provider already
// refuses to configure against an instance below minCoolifyVersion, so the only
// way to reach here without a version is a path that never called Configure
// (unit tests, mostly). Assuming the newest behaviour there keeps those tests
// exercising the full payload.
func (c *Client) SupportsApplicationSettings() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minApplicationSettingsVersion)
}

// SupportsApplicationSettingsV43 reports whether the connected instance accepts
// Coolify >= v4.3.0 application write fields (log drain, GPU settings,
// consistent container name, custom_internal_name, noindex_domains, max_restart_count).
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
func (c *Client) SupportsApplicationSettingsV43() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minApplicationSettingsV43Version)
}

// SupportsApplicationSettingsV44 reports whether the connected instance accepts
// Coolify >= 4.4 application write fields (custom_container_name_prefix).
//
// Empty CoolifyVersion reports true. 4.4-rc.* reports false. A 4.3.0 version
// string reports true (CI edge version lie).
func (c *Client) SupportsApplicationSettingsV44() bool {
	return c.supports44Tip()
}

// minCoolify45Version is the first tagged Coolify release that accepts the
// v4.5.0 write keys (HTTP basic-auth hash settings, backup s3_storage_uuids,
// CloudWatch log drains, and the other allow-list additions in that tag).
const minCoolify45Version = "4.5.0"

// minServiceApplicationRouteVersion is the first Coolify tag that
// registers GET and PATCH /services/{uuid}/applications. Absent on
// v4.1.2. Present from v4.2.0.
const minServiceApplicationRouteVersion = "4.2.0"

// minServiceAppForceHTTPSVersion is the first Coolify tag whose
// ServiceApplicationsController::update allow list includes
// is_force_https_enabled. Absent through v4.3.7. Present from v4.3.8,
// including v4.4-rc.1.
const minServiceAppForceHTTPSVersion = "4.3.8"

// minServiceAppMaxRestartVersion is the first Coolify tag whose
// ServiceApplicationsController::update allow list includes
// max_restart_count. Absent through v4.3.18 and on v4.4-rc.1.
// Present from v4.3.19 and from v4.4.0.
const minServiceAppMaxRestartVersion = "4.3.19"

// SupportsCloudProviderCatalog reports whether Hetzner, DigitalOcean, and
// Vultr list and purchase routes exist. They are absent on v4.1.2 and
// present from v4.2.0.
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// because that release has the routes and because CI edge reuses the string.
func (c *Client) SupportsCloudProviderCatalog() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minApplicationSettingsVersion)
}

// errIfCloudCatalogUnsupported is the error returned before a cloud catalog
// or purchase request when the reported Coolify version is too old.
func (c *Client) errIfCloudCatalogUnsupported() error {
	if c.SupportsCloudProviderCatalog() {
		return nil
	}
	return fmt.Errorf("coolify %s is older than v4.2.0, which added Hetzner, DigitalOcean, and Vultr catalog and purchase routes", c.CoolifyVersion)
}

// SupportsServiceApplicationRoute reports whether the service application
// list and single-application routes exist.
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// because that release has the route and because CI edge reuses the string.
func (c *Client) SupportsServiceApplicationRoute() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minServiceApplicationRouteVersion)
}

// SupportsServiceApplicationForceHTTPS reports whether PATCH
// /services/{uuid}/applications/{app_uuid} accepts is_force_https_enabled.
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// because CI edge has used that string while shipping later APIs.
func (c *Client) SupportsServiceApplicationForceHTTPS() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minServiceAppForceHTTPSVersion)
}

// SupportsServiceApplicationMaxRestart reports whether that same PATCH
// accepts max_restart_count.
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// (CI edge version lie). v4.4-rc.1 reports false: that cut predates the field.
func (c *Client) SupportsServiceApplicationMaxRestart() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minServiceAppMaxRestartVersion)
}

// minCoolify451Version is the first tagged Coolify release that accepts
// use_path_style_endpoint, logdrain_axiom_domain, and
// rolling_update_drain_seconds, and that drops Highlight log drain columns.
const minCoolify451Version = "4.5.1"

// SupportsCoolify451 reports whether the connected instance accepts Coolify
// >= v4.5.1 write fields.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. 4.4-rc.* reports false.
func (c *Client) SupportsCoolify451() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minCoolify451Version)
}

// versionIs46Prerelease reports Coolify 4.6 release candidates. Those
// strings do not parse as 4.6.0, and IsVersionAtLeast treats an
// unparseable version as newest. git_https credentials and integration
// token update landed on the 4.6.0 tag, after 4.6-rc.1.
func versionIs46Prerelease(ver string) bool {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ver)), "v")
	return strings.HasPrefix(v, "4.6-rc") || strings.HasPrefix(v, "4.6.0-rc")
}

// versionIs47Prerelease reports a Coolify 4.7 tag from before the final
// 4.7.0 release. IsVersionAtLeast strips the pre-release suffix, so
// 4.7.0-beta compares as 4.7.0. The v4.7 write fields landed on the
// final 4.7.0 tag, not on earlier 4.7 or 4.7.0 pre-release tags.
func versionIs47Prerelease(ver string) bool {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ver)), "v")
	return strings.HasPrefix(v, "4.7-") || strings.HasPrefix(v, "4.7.0-")
}

// SupportsCoolify46 reports whether the connected instance accepts Coolify
// >= v4.6.0 write fields.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. 4.4-rc.* and
// 4.6-rc.* report false.
func (c *Client) SupportsCoolify46() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) || versionIs46Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minCoolify46Version)
}

// SupportsCoolify47 reports whether the connected instance accepts Coolify
// >= v4.7.0 write fields.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. 4.4-rc.*, 4.6-rc.*,
// and 4.7 pre-release strings report false.
func (c *Client) SupportsCoolify47() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) || versionIs46Prerelease(c.CoolifyVersion) || versionIs47Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minCoolify47Version)
}

// minImageScanMemoryVersion is the first tag that accepts image_scan_memory_mb
// on PATCH /servers/{uuid}/image-scanning. v4.7.0 and v4.7.1 accept only the
// on/off flag.
const minImageScanMemoryVersion = "4.7.2"

// minImageScanLimitsVersion is the first tag that also accepts image_scan_cpus
// and the Syft and Grype timeouts. v4.7.2 still rejects those three keys.
const minImageScanLimitsVersion = "4.7.3"

// SupportsImageScanMemory reports whether PATCH /servers/{uuid}/image-scanning
// accepts image_scan_memory_mb.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. 4.7 pre-releases and
// releases before v4.7.2 report false.
func (c *Client) SupportsImageScanMemory() bool {
	return c.supportsSince(minImageScanMemoryVersion)
}

// SupportsImageScanLimits reports whether the same route accepts
// image_scan_cpus, image_scan_syft_timeout, and image_scan_grype_timeout.
// Memory uses SupportsImageScanMemory, which is one release earlier.
func (c *Client) SupportsImageScanLimits() bool {
	return c.supportsSince(minImageScanLimitsVersion)
}

// minServerPublicIPVersion is the first Coolify tag whose
// PATCH /servers/{uuid} allowed list includes public_ipv4 and public_ipv6.
// Tag v4.7.6 reads the columns for DNS and rejects the keys. Tag v4.7.7
// accepts them. 4.8.0-alpha.0.* parses as 4.8.0, which is new enough.
const minServerPublicIPVersion = "4.7.7"

// SupportsServerPublicIPs reports whether PATCH /servers/{uuid} accepts
// public_ipv4 and public_ipv6.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. Releases before
// v4.7.7 report false.
func (c *Client) SupportsServerPublicIPs() bool {
	return c.supportsSince(minServerPublicIPVersion)
}

// minResourceDeleteFlagsVersion is the first Coolify tag that honors
// delete_backups on application, database, and service deletes, and
// remove_resources_from_server on server deletes. Both are on tag v4.7.7.
// v4.7.6 ignores an unknown delete_backups query, so a true value must
// be rejected instead of leaving the backups behind.
const minResourceDeleteFlagsVersion = "4.7.7"

// SupportsResourceDeleteFlags reports whether destroy queries for
// delete_backups and remove_resources_from_server do what the user asked.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the query. A 4.3.0 version string reports true because CI edge
// has used that string while shipping later APIs. Releases before v4.7.7
// report false.
func (c *Client) SupportsResourceDeleteFlags() bool {
	return c.supportsSince(minResourceDeleteFlagsVersion)
}

// minRestorePreviousIPVersion is the first tagged Coolify release that can
// register POST /servers/{uuid}/previous-ip/restore. The method is on main
// after tag v4.7.13. That tag does not have it. There is no v4.7.14 tag yet.
const minRestorePreviousIPVersion = "4.7.14"

// minRestorePreviousIPMainRelease is the stable version main still reports
// in release.json after the route landed. A main image is not that plain
// string. scripts/plan-version.sh --main appends .YYYYMMDD.N.
const minRestorePreviousIPMainRelease = "4.7.13"

// SupportsRestorePreviousIP reports whether POST /servers/{uuid}/previous-ip/restore
// can be called.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the call. Plain 4.7.13 is refused: that tag does not have the route.
// A main image reports 4.7.13.YYYYMMDD.N (and the same shape after a later
// tag). IsVersionAtLeast keeps only three numeric components and turns a
// non-integer patch tail into patch 0, so those strings would compare as
// 4.7.0 and the POST would never run. The date-stamp shape is recognized
// here instead. 4.7-rc.1 does not parse and would otherwise compare as
// newest, so the existing 4.7 pre-release check still refuses it.
func (c *Client) SupportsRestorePreviousIP() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) || versionIs46Prerelease(c.CoolifyVersion) || versionIs47Prerelease(c.CoolifyVersion) {
		return false
	}
	if release, ok := mainChannelRelease(c.CoolifyVersion); ok {
		return IsVersionAtLeast(release, minRestorePreviousIPMainRelease)
	}
	return IsVersionAtLeast(c.CoolifyVersion, minRestorePreviousIPVersion)
}

// mainChannelRelease is the stable version a Coolify main image is built
// from. The image string is <release>.YYYYMMDD.N from plan-version.sh --main.
// A plain tag such as 4.7.13 is not this shape.
func mainChannelRelease(ver string) (string, bool) {
	v := strings.TrimPrefix(strings.TrimSpace(ver), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 5 {
		return "", false
	}
	for _, part := range parts[:3] {
		if !digitsOnly(part) {
			return "", false
		}
	}
	if len(parts[3]) != 8 || !digitsOnly(parts[3]) {
		return "", false
	}
	if !digitsOnly(parts[4]) || parts[4] == "0" {
		return "", false
	}
	return parts[0] + "." + parts[1] + "." + parts[2], true
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func reportedCoolifyVersion(c *Client) string {
	if c == nil || c.CoolifyVersion == "" {
		return "unknown"
	}
	return c.CoolifyVersion
}

func (c *Client) supportsSince(min string) bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) || versionIs46Prerelease(c.CoolifyVersion) || versionIs47Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, min)
}

// SupportsHighlightLogDrain reports whether GET server settings still include
// the Highlight log drain columns. Coolify 4.5.1 dropped them.
//
// Empty CoolifyVersion reports false (newest instances no longer have the
// columns). 4.4-rc.* and releases before 4.5.1 report true.
func (c *Client) SupportsHighlightLogDrain() bool {
	if c == nil {
		return false
	}
	return !c.SupportsCoolify451()
}

// SupportsCoolify45 reports whether the connected instance accepts Coolify
// >= v4.5.0 write fields.
//
// Empty CoolifyVersion reports true so unit tests that never call Configure
// exercise the new payload. A 4.3.0 version string reports true because CI
// edge has used that string while shipping later APIs. 4.4-rc.* reports false.
func (c *Client) SupportsCoolify45() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minCoolify45Version)
}

// supports44Tip is the shared Coolify 4.4-tip gate (not v4.4-rc.1).
// Empty version assumes newest. 4.3.0 is treated as maybe-tip (CI edge lie).
func (c *Client) supports44Tip() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minApplicationSettingsV44Version)
}

// minSMTPEhloDomainVersion is the first Coolify version string that accepts
// smtp_ehlo_domain on GET/PATCH /notifications/email.
//
// The field landed on branch v4.x in coollabsio/coolify#11398 after tag
// v4.3.9 and is in git tag v4.3.10 (and 4.4-rc.1). Sending the key to
// v4.3.9 extra-key 422s.
const minSMTPEhloDomainVersion = "4.3.10"

// versionStringLagsTip reports GET /api/v1/version values that Coolify
// :edge has used while already shipping later tip APIs.
//
// CI edge has reported "4.3.0" after tag v4.3.10 fields such as
// smtp_ehlo_domain landed. Treat that string as "maybe tip" so the
// provider sends the field. A real 4.3.0 install extra-key 422s if the
// user sets a tip-only attribute.
func versionStringLagsTip(ver string) bool {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ver)), "v")
	return strings.HasPrefix(v, "4.3.0")
}

// minAPIEnableRemovedVersion is the first Coolify release that deleted
// GET and POST /api/v1/enable (coollabsio/coolify#12163, tag v4.5.0).
// v4.4.7 and v4.4-rc.1 still register the route. POST /disable remains.
const minAPIEnableRemovedVersion = "4.5.0"

// apiEnableRouteWithoutProbe decides whether POST /api/v1/enable exists
// from the version string alone.
//
// available is meaningful only when needsProbe is false. needsProbe is
// set for the CI edge version string "4.3.0": that image has shipped
// both the old route and, once rebuilt from main, the 4.5 removal.
// Honest versions at or above 4.5.0 report the route absent. An empty
// version reports it present so callers that never ran Configure keep
// posting /enable. A string that does not parse is treated as newest,
// so the route is reported absent.
func apiEnableRouteWithoutProbe(ver string) (available, needsProbe bool) {
	if ver == "" {
		return true, false
	}
	if versionStringLagsTip(ver) {
		return false, true
	}
	if versionIs44Prerelease(ver) {
		return true, false
	}
	if IsVersionAtLeast(ver, minAPIEnableRemovedVersion) {
		return false, false
	}
	return true, false
}

// minPreviewDomainUpdateVersion is the first Coolify git tag whose API
// exposes PATCH /applications/{uuid}/previews/{pull_request_id}.
// Absent from tag v4.3.14; present in v4.3.15 and later.
const minPreviewDomainUpdateVersion = "4.3.15"

// SupportsPreviewDomainUpdate reports whether the connected instance
// accepts PATCH preview domains.
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
// A 4.3.0 version string also reports true: CI edge lies with that
// string while shipping later tip routes. Acc tests must still probe
// the route before writing so a real 4.3.0 unmatched 404 is skipped.
func (c *Client) SupportsPreviewDomainUpdate() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minPreviewDomainUpdateVersion)
}

// minPortsExposesCreateVersion is the first Coolify tag whose docker-image
// create accepts an absent ports_exposes and stores null. v4.1.0 and v4.1.1
// use a `required` rule and 422 on an absent key.
const minPortsExposesCreateVersion = "4.1.2"

// SupportsPortsExposesCreate reports whether POST /applications/dockerimage
// accepts an absent ports_exposes (a zero-port app).
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
func (c *Client) SupportsPortsExposesCreate() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minPortsExposesCreateVersion)
}

// minPortsExposesClearVersion is the first Coolify tag whose application
// update accepts ports_exposes: null (clears a stored value). v4.1.2 through
// v4.3.14 use the shared `string|regex` rule with no nullable and 422 on null.
const minPortsExposesClearVersion = "4.3.15"

// SupportsPortsExposesClear reports whether PATCH /applications/{uuid} accepts
// ports_exposes: null (clearing a stored value).
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
// A 4.3.0 version string stays false: that string is also a real Coolify
// release, and null is rejected through v4.3.14.
func (c *Client) SupportsPortsExposesClear() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minPortsExposesClearVersion)
}

// SupportsSMTPEhloDomain reports whether the connected instance accepts
// smtp_ehlo_domain on email notification GET/PATCH.
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
// A 4.3.0 version string also reports true: CI edge lies with that
// string while shipping later tip fields. Acc tests must still extra-key
// probe before writing so a real 4.3.0 extra-key 422 is skipped.
func (c *Client) SupportsSMTPEhloDomain() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minSMTPEhloDomainVersion)
}

// SupportsServerRole reports whether the connected instance accepts
// server_role on POST/PATCH /servers and rejects is_build_server.
// Same floor as minApplicationSettingsV44Version (Coolify 4.4 tip).
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
// A 4.3.0 version string also reports true: CI edge lies with that
// string while shipping later tip APIs. Acc tests must still extra-key
// probe before treating a 422 as a provider bug.
// 4.4-rc.* reports false: v4.4-rc.1 was cut without server_role.
func (c *Client) SupportsServerRole() bool {
	return c.supports44Tip()
}

// SupportsCoolify44Tip reports whether the connected instance is Coolify 4.4
// tip (not v4.4-rc.1 and not the v4.3.23 pin). Empty CoolifyVersion reports
// true. A 4.3.0 version string reports true because CI edge has used that
// string while shipping later tip APIs.
func (c *Client) SupportsCoolify44Tip() bool {
	return c.supports44Tip()
}

// SupportsSentinelTrafficSettings reports whether PATCH /servers/{uuid}/sentinel
// accepts GeoIP and traffic retention fields (Coolify 4.4 tip, not v4.4-rc.1).
func (c *Client) SupportsSentinelTrafficSettings() bool {
	return c.supports44Tip()
}

// minMissingBackupNotificationDaysVersion is the first Coolify git tag
// whose database backup create/update allow lists include
// missing_backup_notification_days.
//
// The field landed in tag v4.3.18 (and later 4.3.x tip). It is absent
// from v4.3.17 and from v4.4-rc.1 (that rc was cut before the field).
const minMissingBackupNotificationDaysVersion = "4.3.18"

// versionIs44Prerelease reports Coolify 4.4 release-candidate version
// strings. Those cuts predate missing_backup_notification_days.
func versionIs44Prerelease(ver string) bool {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ver)), "v")
	return strings.HasPrefix(v, "4.4-rc") || strings.HasPrefix(v, "4.4.0-rc")
}

// SupportsMissingBackupNotificationDays reports whether the connected
// instance accepts missing_backup_notification_days on database backup
// create and update.
//
// Empty CoolifyVersion reports true (same rationale as SupportsApplicationSettings).
// A 4.3.0 version string also reports true: CI edge lies with that
// string while shipping later tip fields. Acc tests must still extra-key
// probe before writing so a real 4.3.0 extra-key 422 is skipped.
// 4.4-rc.* reports false: v4.4-rc.1 was cut without the write field.
func (c *Client) SupportsMissingBackupNotificationDays() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minMissingBackupNotificationDaysVersion)
}

// minVolumeBackupShowVersion is the first Coolify line whose
// GET .../storages/{uuid}/backups returns the schedule. That route is on
// v4.8.0-rc.1 (preview). v4.7.10 and older have PUT and DELETE only.
const minVolumeBackupShowVersion = "4.8.0"

// SupportsVolumeBackupShow reports whether Read can refresh a storage
// backup schedule. An empty version stays false: a missing GET is a 404,
// and treating that as "schedule deleted" would drop state.
func (c *Client) SupportsVolumeBackupShow() bool {
	if c == nil || strings.TrimSpace(c.CoolifyVersion) == "" {
		return false
	}
	return IsVersionAtLeast(c.CoolifyVersion, minVolumeBackupShowVersion)
}

// minVolumeBackupMissingNotificationDaysVersion is the first Coolify git tag
// whose volume-backup upsert allow list includes missing_backup_notification_days.
// Tag v4.4.0 does not. Tag v4.4.1 does. Database backups gained the same
// column earlier (v4.3.18); this gate is only the volume-backup write.
const minVolumeBackupMissingNotificationDaysVersion = "4.4.1"

// SupportsVolumeBackupMissingNotificationDays reports whether PUT
// .../storages/{uuid}/backups accepts missing_backup_notification_days.
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// because CI edge has used that string while shipping later tip APIs.
// 4.4-rc.* and v4.4.0 report false.
func (c *Client) SupportsVolumeBackupMissingNotificationDays() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minVolumeBackupMissingNotificationDaysVersion)
}

// minTrafficIPModeVersion is the first Coolify git tag whose Sentinel
// update allow list includes traffic_ip_mode. Tag v4.4.0 and v4.4.1 do not.
// Tag v4.4.2 does. Those earlier 4.4 tags still accept the other traffic fields.
const minTrafficIPModeVersion = "4.4.2"

// SupportsTrafficIPMode reports whether PATCH /servers/{uuid}/sentinel
// accepts traffic_ip_mode (full, anonymized, or off).
//
// Empty CoolifyVersion reports true. A 4.3.0 version string reports true
// because CI edge has used that string while shipping later tip APIs.
// 4.4-rc.* and releases before v4.4.2 report false.
func (c *Client) SupportsTrafficIPMode() bool {
	if c == nil || c.CoolifyVersion == "" {
		return true
	}
	if versionIs44Prerelease(c.CoolifyVersion) {
		return false
	}
	if versionStringLagsTip(c.CoolifyVersion) {
		return true
	}
	return IsVersionAtLeast(c.CoolifyVersion, minTrafficIPModeVersion)
}

// IsVersionAtLeast compares two semver-like version strings (e.g. "4.0.0").
// Returns true if actual >= minimum. Non-parseable versions return true
// to avoid blocking on unexpected version formats.
func IsVersionAtLeast(actual, minimum string) bool {
	parse := func(v string) (int, int, int, bool) {
		v = strings.TrimPrefix(v, "v")
		parts := strings.SplitN(v, ".", 3)
		if len(parts) < 2 {
			return 0, 0, 0, false
		}
		major, err1 := strconv.Atoi(parts[0])
		minor, err2 := strconv.Atoi(parts[1])
		patch := 0
		if len(parts) == 3 {
			// Strip pre-release suffix (e.g. "0-beta.335")
			p := strings.SplitN(parts[2], "-", 2)[0]
			patch, _ = strconv.Atoi(p)
		}
		if err1 != nil || err2 != nil {
			return 0, 0, 0, false
		}
		return major, minor, patch, true
	}
	aMaj, aMin, aPat, aOk := parse(actual)
	mMaj, mMin, mPat, mOk := parse(minimum)
	if !aOk || !mOk {
		return true
	}
	if aMaj != mMaj {
		return aMaj > mMaj
	}
	if aMin != mMin {
		return aMin > mMin
	}
	return aPat >= mPat
}

// SupportsApplicationDirectoryMount reports whether coolify_directory_mount
// may call the application file-storage API.
//
// Empty, whitespace, 4.3.0, anything older than 4.4.0, unparseable strings,
// and 4.4 release candidates are false. A later pre-release such as
// 4.8.0-rc.1 and a main-channel 4.7.13.YYYYMMDD.N are true when the numeric
// triple is at least 4.4.0.
//
// This does not call SupportsCoolify44Tip, supports44Tip, or IsVersionAtLeast.
// Those return true for an empty version, for 4.3.0, or when parsing fails,
// and IsVersionAtLeast treats 4.4.0-rc.1 as 4.4.0. A wrong allow would DELETE
// on a build whose outside-path early return was not verified.
func (c *Client) SupportsApplicationDirectoryMount() bool {
	if c == nil || strings.TrimSpace(c.CoolifyVersion) == "" {
		return false
	}
	ver := strings.TrimSpace(c.CoolifyVersion)
	if versionStringLagsTip(ver) || versionIs44Prerelease(ver) {
		return false
	}
	if release, ok := mainChannelRelease(ver); ok {
		return directoryMountTripleAllowed(release)
	}
	return directoryMountTagAllowed(ver)
}

// directoryMountTripleAllowed parses major.minor.patch and compares it to 4.4.0.
// A failed parse is false. It does not call IsVersionAtLeast.
func directoryMountTripleAllowed(release string) bool {
	parts := strings.Split(release, ".")
	if len(parts) != 3 {
		return false
	}
	major, ok1 := atoiDigits(parts[0])
	minor, ok2 := atoiDigits(parts[1])
	patch, ok3 := atoiDigits(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return false
	}
	return versionTripleAtLeast(major, minor, patch, 4, 4, 0)
}

// directoryMountTagAllowed parses an optional leading v, then major.minor
// or major.minor.patch, with at most one hyphen suffix on the patch.
// A missing patch is 0. Extra dots and non-integer components are false.
func directoryMountTagAllowed(ver string) bool {
	v := strings.TrimSpace(ver)
	if v == "" {
		return false
	}
	if v[0] == 'v' || v[0] == 'V' {
		v = v[1:]
	}
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, ok1 := atoiDigits(parts[0])
	minor, ok2 := atoiDigits(parts[1])
	if !ok1 || !ok2 {
		return false
	}
	patch := 0
	if len(parts) == 3 {
		parsed, ok := directoryMountPatch(parts[2])
		if !ok {
			return false
		}
		patch = parsed
	}
	return versionTripleAtLeast(major, minor, patch, 4, 4, 0)
}

func directoryMountPatch(part string) (int, bool) {
	if strings.Count(part, "-") > 1 {
		return 0, false
	}
	num := part
	if i := strings.IndexByte(part, '-'); i >= 0 {
		if i == 0 || i == len(part)-1 {
			return 0, false
		}
		num = part[:i]
	}
	return atoiDigits(num)
}

func atoiDigits(s string) (int, bool) {
	if !digitsOnly(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func versionTripleAtLeast(major, minor, patch, wantMajor, wantMinor, wantPatch int) bool {
	if major != wantMajor {
		return major > wantMajor
	}
	if minor != wantMinor {
		return minor > wantMinor
	}
	return patch >= wantPatch
}

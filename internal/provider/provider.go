//go:generate tfplugindocs generate --provider-name coolify --provider-dir ../.. --rendered-provider-name coolify
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/apisettings"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/application"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationarchive"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationdestination"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationdestinationdeploy"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationexec"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationmetrics"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationpreview"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationpreviewapproval"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/applicationtraffic"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/backupexecution"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/cloudinitscript"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/cloudtoken"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/cloudtokenvalidate"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/backup"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/clickhouse"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/dragonfly"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/influxdb"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/keydb"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/mariadb"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/mongodb"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/mysql"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/postgresql"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/redis"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/database/sqlite"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/databasemetrics"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/deployment"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/destination"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/digitalocean"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/directorymount"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/environment"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/environmentvariable"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/envsbulk"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/giteaapp"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/githubapp"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/gitlabapp"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/health"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/hetzner"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/hostinger"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/instanceemail"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/integrationtoken"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationdiscord"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationemail"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationgotify"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationntfy"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationpushover"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationslack"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationtelegram"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/notificationwebhook"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/privatekey"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/project"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/projectconfig"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/resourceaction"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/resourcelist"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/resourcetag"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/s3storage"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/s3storagevalidate"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/scheduledtask"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/secretmanagersource"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/server"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/servercftunnel"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverdockercleanup"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverexec"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverimagescan"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverlogdrain"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/servermetrics"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverproxy"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serverregistry"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serversentinel"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/servervalidate"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/service"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serviceactivity"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/serviceapplication"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/servicetraffic"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/sharedenv"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/storage"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/storagebackupexecution"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/tag"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/team"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/teamsettings"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/version"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/volumebackup"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/vulnerability"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/vultr"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const minCoolifyVersion = "4.1.0"

var _ provider.Provider = (*coolifyProvider)(nil)

type coolifyProvider struct{ version string }
type coolifyProviderModel struct {
	Endpoint          types.String         `tfsdk:"endpoint"`
	Token             types.String         `tfsdk:"token"`
	RetryMax          types.Int64          `tfsdk:"retry_max"`
	RetryMinWait      types.Int64          `tfsdk:"retry_min_wait"`
	RetryMaxWait      types.Int64          `tfsdk:"retry_max_wait"`
	CACert            types.String         `tfsdk:"ca_cert"`
	Insecure          types.Bool           `tfsdk:"insecure"`
	RequestTimeout    types.Int64          `tfsdk:"request_timeout"`
	ClientCert        types.String         `tfsdk:"client_cert"`
	ClientKey         types.String         `tfsdk:"client_key"`
	TLSServerName     types.String         `tfsdk:"tls_server_name"`
	CFAccessClientID  types.String         `tfsdk:"cf_access_client_id"`
	CFAccessClientSec types.String         `tfsdk:"cf_access_client_secret"`
	Headers           types.Map            `tfsdk:"headers"`
	Proxy             *proxyModel          `tfsdk:"proxy"`
	HeaderCommand     []headerCommandModel `tfsdk:"header_command"`
}

type proxyModel struct {
	URL      types.String `tfsdk:"url"`
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
	NoProxy  types.String `tfsdk:"no_proxy"`
}

type headerCommandModel struct {
	Name    types.String `tfsdk:"name"`
	Command types.List   `tfsdk:"command"`
	Prefix  types.String `tfsdk:"prefix"`
	Timeout types.Int64  `tfsdk:"timeout"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &coolifyProvider{version: version} }
}
func (p *coolifyProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "coolify"
	resp.Version = p.version
}
func (p *coolifyProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{MarkdownDescription: "The Coolify provider manages resources in a Coolify instance.", Attributes: map[string]schema.Attribute{
		"endpoint":                schema.StringAttribute{MarkdownDescription: "Coolify API endpoint. Env: COOLIFY_ENDPOINT.", Optional: true},
		"token":                   schema.StringAttribute{MarkdownDescription: "Coolify API token. Env: COOLIFY_TOKEN.", Optional: true, Sensitive: true},
		"retry_max":               schema.Int64Attribute{MarkdownDescription: "Maximum number of API request retries (default: 3).", Optional: true},
		"retry_min_wait":          schema.Int64Attribute{MarkdownDescription: "Minimum wait between retries in seconds (default: 1).", Optional: true},
		"retry_max_wait":          schema.Int64Attribute{MarkdownDescription: "Maximum wait between retries in seconds (default: 30).", Optional: true},
		"ca_cert":                 schema.StringAttribute{MarkdownDescription: "PEM-encoded CA certificate to trust for TLS connections to the Coolify API. Use this when your Coolify instance uses a self-signed certificate or an internal CA. Env: `COOLIFY_CA_CERT`.", Optional: true},
		"insecure":                schema.BoolAttribute{MarkdownDescription: "Skip TLS certificate verification. **Not recommended for production.** Use `ca_cert` instead when possible. Env: `COOLIFY_INSECURE`.", Optional: true},
		"request_timeout":         schema.Int64Attribute{MarkdownDescription: "Per-attempt HTTP timeout in seconds (default: 30, maximum: 300). This does not change the 30 second dial timeout or the 10 second TLS handshake timeout. A value below 30 also limits the dial, because the client timeout covers the whole attempt. Retries start a new attempt with the same limit. Env: `COOLIFY_REQUEST_TIMEOUT`.", Optional: true, Validators: []validator.Int64{int64validator.Between(1, 300)}},
		"client_cert":             schema.StringAttribute{MarkdownDescription: "PEM-encoded client certificate for mutual TLS. Set this together with `client_key`, or set neither. `ca_cert` is still the trust anchor for the Coolify server. Env: `COOLIFY_CLIENT_CERT`.", Optional: true},
		"client_key":              schema.StringAttribute{MarkdownDescription: "PEM-encoded private key for `client_cert`. Unencrypted PKCS#8 or PKCS#1. Encrypted keys are rejected. Env: `COOLIFY_CLIENT_KEY`.", Optional: true, Sensitive: true},
		"tls_server_name":         schema.StringAttribute{MarkdownDescription: "DNS name to use for TLS SNI and certificate verification when it differs from the host in `endpoint`. The HTTP Host header stays the endpoint host, so a name-based router still needs that name in `endpoint`. Env: `COOLIFY_TLS_SERVER_NAME`.", Optional: true},
		"cf_access_client_id":     schema.StringAttribute{MarkdownDescription: "Cloudflare Access `CF-Access-Client-Id` header value. Required when the Coolify instance is behind Cloudflare Access. Env: `COOLIFY_CF_ACCESS_CLIENT_ID`.", Optional: true},
		"cf_access_client_secret": schema.StringAttribute{MarkdownDescription: "Cloudflare Access `CF-Access-Client-Secret` header value. Required when the Coolify instance is behind Cloudflare Access. Env: `COOLIFY_CF_ACCESS_CLIENT_SECRET`.", Optional: true, Sensitive: true},
		"headers": schema.MapAttribute{
			MarkdownDescription: "Extra HTTP headers sent with every request to the Coolify API, for a proxy in front of Coolify that authenticates requests " +
				"(for example `Proxy-Authorization` for Google Cloud IAP). `Authorization`, `Accept`, `Content-Type`, `Content-Length`, `Host`, and `User-Agent` " +
				"cannot be set, since the provider sets them itself. `CF-Access-Client-Id` cannot be set together with `cf_access_client_id`, " +
				"nor `CF-Access-Client-Secret` with `cf_access_client_secret`. A redirect to a different host drops these headers and the Cloudflare Access headers. " +
				"Env: `COOLIFY_HEADERS`, a JSON object of strings, used only when this attribute is not set.",
			ElementType: types.StringType,
			Optional:    true,
			Sensitive:   true,
		},
	}, Blocks: map[string]schema.Block{
		"proxy":          proxyBlock(),
		"header_command": headerCommandBlock(),
	}}
}
func (p *coolifyProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config coolifyProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	endpoint := os.Getenv("COOLIFY_ENDPOINT")
	if !config.Endpoint.IsNull() && !config.Endpoint.IsUnknown() {
		endpoint = config.Endpoint.ValueString()
	}
	switch {
	case endpoint == "":
		resp.Diagnostics.AddError("Missing Coolify Endpoint", "Set endpoint in provider block or COOLIFY_ENDPOINT env var.")
	case !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://"):
		resp.Diagnostics.AddError("Invalid Coolify Endpoint", "Endpoint must start with http:// or https://.")
	case strings.HasPrefix(endpoint, "http://"):
		if httpEndpointWarnsCleartext(endpoint) {
			resp.Diagnostics.AddWarning(
				"Insecure Coolify Endpoint",
				"The endpoint uses plain HTTP. The API token will be sent in cleartext. Use https:// for non-local endpoints.",
			)
		}
	}
	token := os.Getenv("COOLIFY_TOKEN")
	if !config.Token.IsNull() && !config.Token.IsUnknown() {
		token = config.Token.ValueString()
	}
	if token == "" {
		resp.Diagnostics.AddError("Missing Coolify Token", "Set token in provider block or COOLIFY_TOKEN env var.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	endpoint = strings.TrimRight(endpoint, "/")
	cfg := buildClientConfig(config)
	resp.Diagnostics.Append(configureHeaders(ctx, config, &cfg)...)
	resp.Diagnostics.Append(configureConnectivity(ctx, endpoint, config, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !validateProviderTLS(cfg, resp) {
		return
	}
	c := client.New(endpoint, token, cfg)
	if p.version != "" {
		c.UserAgent = "terraform-provider-coolify/" + p.version
	}

	// Validate the connection and Coolify version.
	coolifyVersion, err := c.GetVersion(ctx)
	if err != nil {
		diagnosticEndpoint := redactEndpointForDiagnostics(endpoint)
		resp.Diagnostics.AddError(
			"Unable to connect to Coolify",
			"The provider could not reach the Coolify API at "+diagnosticEndpoint+". "+
				"Verify that the endpoint is correct, the server is running, "+
				"and the API token is valid.\n\nError: "+err.Error(),
		)
		return
	}
	if !isVersionAtLeast(coolifyVersion, minCoolifyVersion) {
		resp.Diagnostics.AddError(
			"Unsupported Coolify version",
			fmt.Sprintf("The connected Coolify instance is running %s, but this provider requires %s or later. Please upgrade your Coolify instance.", coolifyVersion, minCoolifyVersion),
		)
		return
	}
	// Remembered so write paths can gate fields the connected version rejects
	// (see client.SupportsApplicationSettings).
	c.CoolifyVersion = coolifyVersion

	tflog.Debug(ctx, "provider configured", map[string]interface{}{
		"endpoint": redactEndpointForDiagnostics(endpoint),
		"version":  p.version,
	})

	resp.DataSourceData = c
	resp.ResourceData = c
}

// httpEndpointWarnsCleartext is true for plain HTTP whose host is not
// localhost, 127.0.0.1, or ::1. Hostname drops userinfo and IPv6
// brackets. Unparsable URLs warn. Private LAN addresses still warn.
func httpEndpointWarnsCleartext(endpoint string) bool {
	if !strings.HasPrefix(endpoint, "http://") {
		return false
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return true
	}
	switch parsed.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return false
	default:
		return true
	}
}

func redactEndpointForDiagnostics(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.User == nil {
		return endpoint
	}
	if _, hasPassword := parsed.User.Password(); hasPassword {
		parsed.User = url.UserPassword("REDACTED", "REDACTED")
	} else {
		parsed.User = url.User("REDACTED")
	}
	return parsed.String()
}

func (p *coolifyProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		// Applications (sorted by type suffix).
		application.NewResource,
		application.NewDockerResource,
		application.NewDockerfileResource,
		application.NewGitHubAppResource,
		application.NewGiteaAppResource,
		application.NewPrivateGitResource,
		// Databases (sorted alphabetically).
		clickhouse.NewResource,
		dragonfly.NewResource,
		influxdb.NewResource,
		keydb.NewResource,
		mariadb.NewResource,
		mongodb.NewResource,
		mysql.NewResource,
		postgresql.NewResource,
		redis.NewResource,
		sqlite.NewResource,
		// Other resources (sorted alphabetically by type name).
		apisettings.NewResource,                  // coolify_api_settings
		applicationarchive.NewResource,           // coolify_application_archive
		applicationarchive.NewDeployResource,     // coolify_application_archive_deploy
		applicationdestination.NewResource,       // coolify_application_destination
		applicationdestinationdeploy.NewResource, // coolify_application_destination_deploy
		applicationexec.NewResource,              // coolify_application_exec
		applicationpreview.NewResource,           // coolify_application_preview
		applicationpreviewapproval.NewResource,   // coolify_application_preview_approval
		backupexecution.NewResource,              // coolify_backup_execution
		cloudinitscript.NewResource,              // coolify_cloud_init_script
		cloudtoken.NewResource,                   // coolify_cloud_token
		cloudtokenvalidate.NewResource,           // coolify_cloud_token_validate
		backup.NewResource,                       // coolify_database_backup
		deployment.NewResource,                   // coolify_deployment
		destination.NewResource,                  // coolify_destination
		directorymount.NewResource,               // coolify_directory_mount
		environment.NewResource,                  // coolify_environment
		environmentvariable.NewResource,          // coolify_environment_variable
		envsbulk.NewResource,                     // coolify_envs_bulk
		githubapp.NewResource,                    // coolify_github_app
		gitlabapp.NewResource,                    // coolify_gitlab_app
		instanceemail.NewResource,                // coolify_instance_email_settings
		integrationtoken.NewResource,             // coolify_integration_token
		secretmanagersource.NewResource,          // coolify_secret_manager_source
		notificationdiscord.NewResource,          // coolify_notification_discord
		notificationemail.NewResource,            // coolify_notification_email
		notificationgotify.NewResource,           // coolify_notification_gotify
		notificationntfy.NewResource,             // coolify_notification_ntfy
		notificationpushover.NewResource,         // coolify_notification_pushover
		notificationslack.NewResource,            // coolify_notification_slack
		notificationtelegram.NewResource,         // coolify_notification_telegram
		notificationwebhook.NewResource,          // coolify_notification_webhook
		privatekey.NewResource,                   // coolify_private_key
		project.NewResource,                      // coolify_project
		projectconfig.NewApplyResource,           // coolify_project_config_apply
		projectconfig.NewLinkResource,            // coolify_project_config_link
		projectconfig.NewPlanResource,            // coolify_project_config_plan
		projectconfig.NewRevisionActionResource,  // coolify_project_config_revision_action
		projectconfig.NewTemplateResource,        // coolify_project_config_template
		projectconfig.NewTemplatePlanResource,    // coolify_project_config_template_plan
		resourceaction.NewResource,               // coolify_resource_action
		resourcetag.NewResource,                  // coolify_resource_tag
		s3storage.NewResource,                    // coolify_s3_storage
		s3storagevalidate.NewResource,            // coolify_s3_storage_validate
		scheduledtask.NewResource,                // coolify_scheduled_task
		server.NewResource,                       // coolify_server
		servercftunnel.NewResource,               // coolify_server_cloudflare_tunnel
		digitalocean.NewResource,                 // coolify_server_digitalocean
		serverdockercleanup.NewResource,          // coolify_server_docker_cleanup
		serverregistry.NewResource,               // coolify_server_docker_registry
		serverexec.NewResource,                   // coolify_server_exec
		hetzner.NewResource,                      // coolify_server_hetzner
		hostinger.NewResource,                    // coolify_server_hostinger
		serverimagescan.NewResource,              // coolify_server_image_scanning
		serverlogdrain.NewResource,               // coolify_server_log_drain
		serverproxy.NewResource,                  // coolify_server_proxy
		serversentinel.NewResource,               // coolify_server_sentinel
		vultr.NewResource,                        // coolify_server_vultr
		servervalidate.NewResource,               // coolify_server_validate
		service.NewResource,                      // coolify_service
		serviceapplication.NewResource,           // coolify_service_application
		sharedenv.NewResource,                    // coolify_shared_environment_variable
		storage.NewResource,                      // coolify_storage
		volumebackup.NewResource,                 // coolify_storage_backup
		tag.NewResource,                          // coolify_tag
		teamsettings.NewResource,                 // coolify_team_settings
	}
}

func (p *coolifyProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		application.NewDataSource,
		application.NewListDataSource,
		application.NewLogsDataSource,
		applicationmetrics.NewDataSource,
		applicationtraffic.NewDataSource,
		backup.NewExecutionsDataSource,
		cloudinitscript.NewDataSource,
		cloudinitscript.NewListDataSource,
		cloudtoken.NewDataSource,
		cloudtoken.NewListDataSource,
		database.NewDataSource,
		database.NewListDataSource,
		databasemetrics.NewDataSource,
		deployment.NewDataSource,
		destination.NewDataSource,
		destination.NewListDataSource,
		digitalocean.NewImagesDataSource,
		digitalocean.NewRegionsDataSource,
		digitalocean.NewSizesDataSource,
		digitalocean.NewSSHKeysDataSource,
		deployment.NewListDataSource,
		environment.NewDataSource,
		environment.NewListDataSource,
		environmentvariable.NewDataSource,
		environmentvariable.NewListDataSource,
		githubapp.NewBranchesDataSource,
		githubapp.NewDataSource,
		githubapp.NewListDataSource,
		githubapp.NewReposDataSource,
		giteaapp.NewListDataSource,
		gitlabapp.NewDataSource,
		gitlabapp.NewListDataSource,
		health.NewDataSource,
		hetzner.NewFirewallsDataSource,
		hetzner.NewImagesDataSource,
		hetzner.NewLocationsDataSource,
		hetzner.NewNetworksDataSource,
		hetzner.NewServerTypesDataSource,
		hetzner.NewSSHKeysDataSource,
		hostinger.NewCatalogDataSource,
		hostinger.NewDataCentersDataSource,
		hostinger.NewPostInstallScriptsDataSource,
		hostinger.NewSSHKeysDataSource,
		hostinger.NewTemplatesDataSource,
		instanceemail.NewDataSource,
		integrationtoken.NewDataSource,
		integrationtoken.NewListDataSource,
		secretmanagersource.NewDataSource,
		notificationdiscord.NewDataSource,
		notificationemail.NewDataSource,
		notificationgotify.NewDataSource,
		notificationntfy.NewDataSource,
		notificationpushover.NewDataSource,
		notificationslack.NewDataSource,
		notificationtelegram.NewDataSource,
		notificationwebhook.NewDataSource,
		privatekey.NewDataSource,
		privatekey.NewListDataSource,
		project.NewDataSource,
		project.NewListDataSource,
		projectconfig.NewApplicationExportDataSource,
		projectconfig.NewEnvironmentExportDataSource,
		projectconfig.NewRevisionsDataSource,
		resourcelist.NewDataSource,
		s3storage.NewDataSource,
		s3storage.NewListDataSource,
		scheduledtask.NewDataSource,
		scheduledtask.NewExecutionsDataSource,
		scheduledtask.NewListDataSource,
		server.NewDataSource,
		servermetrics.NewDataSource,
		server.NewDomainsDataSource,
		server.NewListDataSource,
		server.NewResourcesDataSource,
		server.NewValidateDataSource,
		serverregistry.NewDataSource,
		service.NewDataSource,
		serviceactivity.NewDataSource,
		servicetraffic.NewDataSource,
		serviceapplication.NewListDataSource,
		service.NewListDataSource,
		storage.NewDataSource,
		storagebackupexecution.NewDataSource, // coolify_storage_backup_executions
		storage.NewListDataSource,
		tag.NewDataSource,
		tag.NewListDataSource,
		team.NewDataSource,
		team.NewListDataSource,
		team.NewMembersDataSource,
		vultr.NewOSDataSource,
		vultr.NewPlansDataSource,
		vultr.NewRegionsDataSource,
		vultr.NewSSHKeysDataSource,
		version.NewDataSource,
		vulnerability.NewDataSource,
		vulnerability.NewListDataSource,
	}
}

func buildClientConfig(config coolifyProviderModel) client.RetryConfig {
	var cfg client.RetryConfig
	if !config.RetryMax.IsNull() {
		cfg.Attempts = int(config.RetryMax.ValueInt64())
	}
	if !config.RetryMinWait.IsNull() {
		cfg.MinWait = time.Duration(config.RetryMinWait.ValueInt64()) * time.Second
	}
	if !config.RetryMaxWait.IsNull() {
		cfg.MaxWait = time.Duration(config.RetryMaxWait.ValueInt64()) * time.Second
	}
	cfg.CACert = os.Getenv("COOLIFY_CA_CERT")
	if !config.CACert.IsNull() && !config.CACert.IsUnknown() {
		cfg.CACert = config.CACert.ValueString()
	}
	if !config.Insecure.IsNull() && !config.Insecure.IsUnknown() {
		cfg.Insecure = config.Insecure.ValueBool()
	} else if strings.EqualFold(os.Getenv("COOLIFY_INSECURE"), "true") {
		cfg.Insecure = true
	}
	cfg.CFAccessClientID = os.Getenv("COOLIFY_CF_ACCESS_CLIENT_ID")
	if !config.CFAccessClientID.IsNull() && !config.CFAccessClientID.IsUnknown() {
		cfg.CFAccessClientID = config.CFAccessClientID.ValueString()
	}
	cfg.CFAccessClientSec = os.Getenv("COOLIFY_CF_ACCESS_CLIENT_SECRET")
	if !config.CFAccessClientSec.IsNull() && !config.CFAccessClientSec.IsUnknown() {
		cfg.CFAccessClientSec = config.CFAccessClientSec.ValueString()
	}
	return cfg
}

// configureHeaders sets cfg.Headers from the headers attribute, or from
// the COOLIFY_HEADERS environment variable (a JSON object of strings) when
// the attribute is not set, then validates them.
func configureHeaders(ctx context.Context, config coolifyProviderModel, cfg *client.RetryConfig) diag.Diagnostics {
	var diags diag.Diagnostics
	source := "The headers attribute"
	if !config.Headers.IsNull() && !config.Headers.IsUnknown() {
		diags.Append(config.Headers.ElementsAs(ctx, &cfg.Headers, false)...)
		if diags.HasError() {
			return diags
		}
	} else if raw := os.Getenv("COOLIFY_HEADERS"); strings.TrimSpace(raw) != "" {
		source = "The COOLIFY_HEADERS environment variable"
		if err := json.Unmarshal([]byte(raw), &cfg.Headers); err != nil {
			// The error never quotes the value, which may hold a credential.
			diags.AddAttributeError(path.Root("headers"), "Invalid COOLIFY_HEADERS",
				"COOLIFY_HEADERS must be a JSON object of strings, such as "+
					`{"Proxy-Authorization":"Bearer <token>"}.`)
			return diags
		}
	}
	if err := cfg.ValidateHeaders(); err != nil {
		diags.AddAttributeError(path.Root("headers"), "Invalid Provider Headers", source+" is not valid:\n"+err.Error())
	}
	return diags
}

// isVersionAtLeast compares two semver-like version strings (e.g. "4.0.0").
// Returns true if actual >= minimum. Non-parseable versions return true
// to avoid blocking on unexpected version formats.
func isVersionAtLeast(actual, minimum string) bool {
	return client.IsVersionAtLeast(actual, minimum)
}

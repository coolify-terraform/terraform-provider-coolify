package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// DiscordNotificationSettings is the current team's Discord notification config.
// Webhook URL is encrypted/hidden unless the token can read sensitive fields.
// Requires Coolify >= v4.3.0.
type DiscordNotificationSettings struct {
	ID          int    `json:"id"`
	TeamID      int    `json:"team_id"`
	Enabled     bool   `json:"discord_enabled"`
	Webhook     string `json:"discord_webhook_url,omitempty"`
	PingEnabled bool   `json:"discord_ping_enabled"`

	DeploymentSuccess    bool   `json:"deployment_success_discord_notifications"`
	DeploymentFailure    bool   `json:"deployment_failure_discord_notifications"`
	StatusChange         bool   `json:"status_change_discord_notifications"`
	RestartLimitReached  bool   `json:"restart_limit_reached_discord_notifications"`
	BackupSuccess        bool   `json:"backup_success_discord_notifications"`
	BackupFailure        bool   `json:"backup_failure_discord_notifications"`
	ScheduledTaskSuccess bool   `json:"scheduled_task_success_discord_notifications"`
	ScheduledTaskFailure bool   `json:"scheduled_task_failure_discord_notifications"`
	DockerCleanupSuccess bool   `json:"docker_cleanup_success_discord_notifications"`
	DockerCleanupFailure bool   `json:"docker_cleanup_failure_discord_notifications"`
	ServerDiskUsage      bool   `json:"server_disk_usage_discord_notifications"`
	ServerReachable      bool   `json:"server_reachable_discord_notifications"`
	ServerUnreachable    bool   `json:"server_unreachable_discord_notifications"`
	ServerPatch          bool   `json:"server_patch_discord_notifications"`
	TraefikOutdated      bool   `json:"traefik_outdated_discord_notifications"`
	ImageVulnerabilities bool   `json:"image_vulnerabilities_discord_notifications"`
	ServerAutoUpdate     bool   `json:"server_auto_update_discord_notifications"`
	PingText             string `json:"discord_ping_text,omitempty"`
}

// UpdateDiscordNotificationInput is the PATCH body for Discord notifications.
// Only non-nil fields are sent.
type UpdateDiscordNotificationInput struct {
	Enabled     *bool   `json:"discord_enabled,omitempty"`
	Webhook     *string `json:"discord_webhook_url,omitempty"`
	PingEnabled *bool   `json:"discord_ping_enabled,omitempty"`

	DeploymentSuccess    *bool   `json:"deployment_success_discord_notifications,omitempty"`
	DeploymentFailure    *bool   `json:"deployment_failure_discord_notifications,omitempty"`
	StatusChange         *bool   `json:"status_change_discord_notifications,omitempty"`
	RestartLimitReached  *bool   `json:"restart_limit_reached_discord_notifications,omitempty"`
	BackupSuccess        *bool   `json:"backup_success_discord_notifications,omitempty"`
	BackupFailure        *bool   `json:"backup_failure_discord_notifications,omitempty"`
	ScheduledTaskSuccess *bool   `json:"scheduled_task_success_discord_notifications,omitempty"`
	ScheduledTaskFailure *bool   `json:"scheduled_task_failure_discord_notifications,omitempty"`
	DockerCleanupSuccess *bool   `json:"docker_cleanup_success_discord_notifications,omitempty"`
	DockerCleanupFailure *bool   `json:"docker_cleanup_failure_discord_notifications,omitempty"`
	ServerDiskUsage      *bool   `json:"server_disk_usage_discord_notifications,omitempty"`
	ServerReachable      *bool   `json:"server_reachable_discord_notifications,omitempty"`
	ServerUnreachable    *bool   `json:"server_unreachable_discord_notifications,omitempty"`
	ServerPatch          *bool   `json:"server_patch_discord_notifications,omitempty"`
	TraefikOutdated      *bool   `json:"traefik_outdated_discord_notifications,omitempty"`
	ImageVulnerabilities *bool   `json:"image_vulnerabilities_discord_notifications,omitempty"`
	ServerAutoUpdate     *bool   `json:"server_auto_update_discord_notifications,omitempty"`
	PingText             *string `json:"discord_ping_text,omitempty"`
}

// SlackNotificationSettings is the current team's Slack notification config.
// Requires Coolify >= v4.3.0.
type SlackNotificationSettings struct {
	ID      int    `json:"id"`
	TeamID  int    `json:"team_id"`
	Enabled bool   `json:"slack_enabled"`
	Webhook string `json:"slack_webhook_url,omitempty"`

	DeploymentSuccess    bool `json:"deployment_success_slack_notifications"`
	DeploymentFailure    bool `json:"deployment_failure_slack_notifications"`
	StatusChange         bool `json:"status_change_slack_notifications"`
	RestartLimitReached  bool `json:"restart_limit_reached_slack_notifications"`
	BackupSuccess        bool `json:"backup_success_slack_notifications"`
	BackupFailure        bool `json:"backup_failure_slack_notifications"`
	ScheduledTaskSuccess bool `json:"scheduled_task_success_slack_notifications"`
	ScheduledTaskFailure bool `json:"scheduled_task_failure_slack_notifications"`
	DockerCleanupSuccess bool `json:"docker_cleanup_success_slack_notifications"`
	DockerCleanupFailure bool `json:"docker_cleanup_failure_slack_notifications"`
	ServerDiskUsage      bool `json:"server_disk_usage_slack_notifications"`
	ServerReachable      bool `json:"server_reachable_slack_notifications"`
	ServerUnreachable    bool `json:"server_unreachable_slack_notifications"`
	ServerPatch          bool `json:"server_patch_slack_notifications"`
	TraefikOutdated      bool `json:"traefik_outdated_slack_notifications"`
	ImageVulnerabilities bool `json:"image_vulnerabilities_slack_notifications"`
	ServerAutoUpdate     bool `json:"server_auto_update_slack_notifications"`
}

// UpdateSlackNotificationInput is the PATCH body for Slack notifications.
type UpdateSlackNotificationInput struct {
	Enabled *bool   `json:"slack_enabled,omitempty"`
	Webhook *string `json:"slack_webhook_url,omitempty"`

	DeploymentSuccess    *bool `json:"deployment_success_slack_notifications,omitempty"`
	DeploymentFailure    *bool `json:"deployment_failure_slack_notifications,omitempty"`
	StatusChange         *bool `json:"status_change_slack_notifications,omitempty"`
	RestartLimitReached  *bool `json:"restart_limit_reached_slack_notifications,omitempty"`
	BackupSuccess        *bool `json:"backup_success_slack_notifications,omitempty"`
	BackupFailure        *bool `json:"backup_failure_slack_notifications,omitempty"`
	ScheduledTaskSuccess *bool `json:"scheduled_task_success_slack_notifications,omitempty"`
	ScheduledTaskFailure *bool `json:"scheduled_task_failure_slack_notifications,omitempty"`
	DockerCleanupSuccess *bool `json:"docker_cleanup_success_slack_notifications,omitempty"`
	DockerCleanupFailure *bool `json:"docker_cleanup_failure_slack_notifications,omitempty"`
	ServerDiskUsage      *bool `json:"server_disk_usage_slack_notifications,omitempty"`
	ServerReachable      *bool `json:"server_reachable_slack_notifications,omitempty"`
	ServerUnreachable    *bool `json:"server_unreachable_slack_notifications,omitempty"`
	ServerPatch          *bool `json:"server_patch_slack_notifications,omitempty"`
	TraefikOutdated      *bool `json:"traefik_outdated_slack_notifications,omitempty"`
	ImageVulnerabilities *bool `json:"image_vulnerabilities_slack_notifications,omitempty"`
	ServerAutoUpdate     *bool `json:"server_auto_update_slack_notifications,omitempty"`
}

// GetDiscordNotifications returns the current team's Discord settings.
// Requires Coolify >= v4.3.0.
func (c *Client) GetDiscordNotifications(ctx context.Context) (*DiscordNotificationSettings, error) {
	var r DiscordNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/discord", nil, &r); err != nil {
		return nil, fmt.Errorf("getting discord notifications: %w", err)
	}
	return &r, nil
}

// UpdateDiscordNotifications updates the current team's Discord settings.
// Requires Coolify >= v4.3.0.
func (c *Client) UpdateDiscordNotifications(ctx context.Context, input UpdateDiscordNotificationInput) (*DiscordNotificationSettings, error) {
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48String("ping_text", &input.PingText); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetDiscordNotifications(ctx)
	}
	var r DiscordNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/discord", input, &r); err != nil {
		return nil, fmt.Errorf("updating discord notifications: %w", err)
	}
	return &r, nil
}

// GetSlackNotifications returns the current team's Slack settings.
// Requires Coolify >= v4.3.0.
func (c *Client) GetSlackNotifications(ctx context.Context) (*SlackNotificationSettings, error) {
	var r SlackNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/slack", nil, &r); err != nil {
		return nil, fmt.Errorf("getting slack notifications: %w", err)
	}
	return &r, nil
}

// UpdateSlackNotifications updates the current team's Slack settings.
// Requires Coolify >= v4.3.0.
func (c *Client) UpdateSlackNotifications(ctx context.Context, input UpdateSlackNotificationInput) (*SlackNotificationSettings, error) {
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetSlackNotifications(ctx)
	}
	var r SlackNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/slack", input, &r); err != nil {
		return nil, fmt.Errorf("updating slack notifications: %w", err)
	}
	return &r, nil
}

// WebhookNotificationSettings is the current team's generic webhook notification config.
// Requires Coolify >= v4.3.0.
type WebhookNotificationSettings struct {
	ID      int    `json:"id"`
	TeamID  int    `json:"team_id"`
	Enabled bool   `json:"webhook_enabled"`
	Webhook string `json:"webhook_url,omitempty"`

	DeploymentSuccess    bool   `json:"deployment_success_webhook_notifications"`
	DeploymentFailure    bool   `json:"deployment_failure_webhook_notifications"`
	StatusChange         bool   `json:"status_change_webhook_notifications"`
	RestartLimitReached  bool   `json:"restart_limit_reached_webhook_notifications"`
	BackupSuccess        bool   `json:"backup_success_webhook_notifications"`
	BackupFailure        bool   `json:"backup_failure_webhook_notifications"`
	ScheduledTaskSuccess bool   `json:"scheduled_task_success_webhook_notifications"`
	ScheduledTaskFailure bool   `json:"scheduled_task_failure_webhook_notifications"`
	DockerCleanupSuccess bool   `json:"docker_cleanup_success_webhook_notifications"`
	DockerCleanupFailure bool   `json:"docker_cleanup_failure_webhook_notifications"`
	ServerDiskUsage      bool   `json:"server_disk_usage_webhook_notifications"`
	ServerReachable      bool   `json:"server_reachable_webhook_notifications"`
	ServerUnreachable    bool   `json:"server_unreachable_webhook_notifications"`
	ServerPatch          bool   `json:"server_patch_webhook_notifications"`
	TraefikOutdated      bool   `json:"traefik_outdated_webhook_notifications"`
	ImageVulnerabilities bool   `json:"image_vulnerabilities_webhook_notifications"`
	ServerAutoUpdate     bool   `json:"server_auto_update_webhook_notifications"`
	AuthorizationHeader  string `json:"webhook_authorization_header,omitempty"`
}

// UpdateWebhookNotificationInput is the PATCH body for webhook notifications.
type UpdateWebhookNotificationInput struct {
	Enabled *bool   `json:"webhook_enabled,omitempty"`
	Webhook *string `json:"webhook_url,omitempty"`

	DeploymentSuccess    *bool   `json:"deployment_success_webhook_notifications,omitempty"`
	DeploymentFailure    *bool   `json:"deployment_failure_webhook_notifications,omitempty"`
	StatusChange         *bool   `json:"status_change_webhook_notifications,omitempty"`
	RestartLimitReached  *bool   `json:"restart_limit_reached_webhook_notifications,omitempty"`
	BackupSuccess        *bool   `json:"backup_success_webhook_notifications,omitempty"`
	BackupFailure        *bool   `json:"backup_failure_webhook_notifications,omitempty"`
	ScheduledTaskSuccess *bool   `json:"scheduled_task_success_webhook_notifications,omitempty"`
	ScheduledTaskFailure *bool   `json:"scheduled_task_failure_webhook_notifications,omitempty"`
	DockerCleanupSuccess *bool   `json:"docker_cleanup_success_webhook_notifications,omitempty"`
	DockerCleanupFailure *bool   `json:"docker_cleanup_failure_webhook_notifications,omitempty"`
	ServerDiskUsage      *bool   `json:"server_disk_usage_webhook_notifications,omitempty"`
	ServerReachable      *bool   `json:"server_reachable_webhook_notifications,omitempty"`
	ServerUnreachable    *bool   `json:"server_unreachable_webhook_notifications,omitempty"`
	ServerPatch          *bool   `json:"server_patch_webhook_notifications,omitempty"`
	TraefikOutdated      *bool   `json:"traefik_outdated_webhook_notifications,omitempty"`
	ImageVulnerabilities *bool   `json:"image_vulnerabilities_webhook_notifications,omitempty"`
	ServerAutoUpdate     *bool   `json:"server_auto_update_webhook_notifications,omitempty"`
	AuthorizationHeader  *string `json:"webhook_authorization_header,omitempty"`
}

// PushoverNotificationSettings is the current team's Pushover notification config.
// Requires Coolify >= v4.3.0.
type PushoverNotificationSettings struct {
	ID       int    `json:"id"`
	TeamID   int    `json:"team_id"`
	Enabled  bool   `json:"pushover_enabled"`
	UserKey  string `json:"pushover_user_key,omitempty"`
	APIToken string `json:"pushover_api_token,omitempty"`

	DeploymentSuccess    bool `json:"deployment_success_pushover_notifications"`
	DeploymentFailure    bool `json:"deployment_failure_pushover_notifications"`
	StatusChange         bool `json:"status_change_pushover_notifications"`
	RestartLimitReached  bool `json:"restart_limit_reached_pushover_notifications"`
	BackupSuccess        bool `json:"backup_success_pushover_notifications"`
	BackupFailure        bool `json:"backup_failure_pushover_notifications"`
	ScheduledTaskSuccess bool `json:"scheduled_task_success_pushover_notifications"`
	ScheduledTaskFailure bool `json:"scheduled_task_failure_pushover_notifications"`
	DockerCleanupSuccess bool `json:"docker_cleanup_success_pushover_notifications"`
	DockerCleanupFailure bool `json:"docker_cleanup_failure_pushover_notifications"`
	ServerDiskUsage      bool `json:"server_disk_usage_pushover_notifications"`
	ServerReachable      bool `json:"server_reachable_pushover_notifications"`
	ServerUnreachable    bool `json:"server_unreachable_pushover_notifications"`
	ServerPatch          bool `json:"server_patch_pushover_notifications"`
	TraefikOutdated      bool `json:"traefik_outdated_pushover_notifications"`
	ImageVulnerabilities bool `json:"image_vulnerabilities_pushover_notifications"`
	ServerAutoUpdate     bool `json:"server_auto_update_pushover_notifications"`
}

// UpdatePushoverNotificationInput is the PATCH body for Pushover notifications.
type UpdatePushoverNotificationInput struct {
	Enabled  *bool   `json:"pushover_enabled,omitempty"`
	UserKey  *string `json:"pushover_user_key,omitempty"`
	APIToken *string `json:"pushover_api_token,omitempty"`

	DeploymentSuccess    *bool `json:"deployment_success_pushover_notifications,omitempty"`
	DeploymentFailure    *bool `json:"deployment_failure_pushover_notifications,omitempty"`
	StatusChange         *bool `json:"status_change_pushover_notifications,omitempty"`
	RestartLimitReached  *bool `json:"restart_limit_reached_pushover_notifications,omitempty"`
	BackupSuccess        *bool `json:"backup_success_pushover_notifications,omitempty"`
	BackupFailure        *bool `json:"backup_failure_pushover_notifications,omitempty"`
	ScheduledTaskSuccess *bool `json:"scheduled_task_success_pushover_notifications,omitempty"`
	ScheduledTaskFailure *bool `json:"scheduled_task_failure_pushover_notifications,omitempty"`
	DockerCleanupSuccess *bool `json:"docker_cleanup_success_pushover_notifications,omitempty"`
	DockerCleanupFailure *bool `json:"docker_cleanup_failure_pushover_notifications,omitempty"`
	ServerDiskUsage      *bool `json:"server_disk_usage_pushover_notifications,omitempty"`
	ServerReachable      *bool `json:"server_reachable_pushover_notifications,omitempty"`
	ServerUnreachable    *bool `json:"server_unreachable_pushover_notifications,omitempty"`
	ServerPatch          *bool `json:"server_patch_pushover_notifications,omitempty"`
	TraefikOutdated      *bool `json:"traefik_outdated_pushover_notifications,omitempty"`
	ImageVulnerabilities *bool `json:"image_vulnerabilities_pushover_notifications,omitempty"`
	ServerAutoUpdate     *bool `json:"server_auto_update_pushover_notifications,omitempty"`
}

// GetWebhookNotifications returns the current team's webhook settings.
// Requires Coolify >= v4.3.0.
func (c *Client) GetWebhookNotifications(ctx context.Context) (*WebhookNotificationSettings, error) {
	var r WebhookNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/webhook", nil, &r); err != nil {
		return nil, fmt.Errorf("getting webhook notifications: %w", err)
	}
	return &r, nil
}

// UpdateWebhookNotifications updates the current team's webhook settings.
// Requires Coolify >= v4.3.0.
func (c *Client) UpdateWebhookNotifications(ctx context.Context, input UpdateWebhookNotificationInput) (*WebhookNotificationSettings, error) {
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48String("authorization_header", &input.AuthorizationHeader); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetWebhookNotifications(ctx)
	}
	var r WebhookNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/webhook", input, &r); err != nil {
		return nil, fmt.Errorf("updating webhook notifications: %w", err)
	}
	return &r, nil
}

// GetPushoverNotifications returns the current team's Pushover settings.
// Requires Coolify >= v4.3.0.
func (c *Client) GetPushoverNotifications(ctx context.Context) (*PushoverNotificationSettings, error) {
	var r PushoverNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/pushover", nil, &r); err != nil {
		return nil, fmt.Errorf("getting pushover notifications: %w", err)
	}
	return &r, nil
}

// UpdatePushoverNotifications updates the current team's Pushover settings.
// Requires Coolify >= v4.3.0.
func (c *Client) UpdatePushoverNotifications(ctx context.Context, input UpdatePushoverNotificationInput) (*PushoverNotificationSettings, error) {
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetPushoverNotifications(ctx)
	}
	var r PushoverNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/pushover", input, &r); err != nil {
		return nil, fmt.Errorf("updating pushover notifications: %w", err)
	}
	return &r, nil
}

// EmailNotificationSettings is the current team's email notification config.
// Requires Coolify >= v4.3.0. Secrets are encrypted/hidden without read:sensitive.
type EmailNotificationSettings struct {
	ID     int `json:"id"`
	TeamID int `json:"team_id"`

	SMTPEnabled     bool   `json:"smtp_enabled"`
	SMTPFromAddress string `json:"smtp_from_address,omitempty"`
	SMTPFromName    string `json:"smtp_from_name,omitempty"`
	SMTPRecipients  string `json:"smtp_recipients,omitempty"`
	SMTPHost        string `json:"smtp_host,omitempty"`
	SMTPPort        *int   `json:"smtp_port,omitempty"`
	SMTPEncryption  string `json:"smtp_encryption,omitempty"`
	SMTPUsername    string `json:"smtp_username,omitempty"`
	SMTPPassword    string `json:"smtp_password,omitempty"`
	SMTPTimeout     *int   `json:"smtp_timeout,omitempty"`
	// SMTPEhloDomain is the hostname sent with SMTP EHLO. Coolify >= v4.3.10
	// (coollabsio/coolify#11398). Pointer so GET JSON null (unset column) decodes.
	SMTPEhloDomain   *string `json:"smtp_ehlo_domain,omitempty"`
	ResendEnabled    bool    `json:"resend_enabled"`
	ResendAPIKey     string  `json:"resend_api_key,omitempty"`
	UseInstanceEmail bool    `json:"use_instance_email_settings"`

	DeploymentSuccess    bool   `json:"deployment_success_email_notifications"`
	DeploymentFailure    bool   `json:"deployment_failure_email_notifications"`
	StatusChange         bool   `json:"status_change_email_notifications"`
	RestartLimitReached  bool   `json:"restart_limit_reached_email_notifications"`
	BackupSuccess        bool   `json:"backup_success_email_notifications"`
	BackupFailure        bool   `json:"backup_failure_email_notifications"`
	ScheduledTaskSuccess bool   `json:"scheduled_task_success_email_notifications"`
	ScheduledTaskFailure bool   `json:"scheduled_task_failure_email_notifications"`
	DockerCleanupSuccess bool   `json:"docker_cleanup_success_email_notifications"`
	DockerCleanupFailure bool   `json:"docker_cleanup_failure_email_notifications"`
	ServerDiskUsage      bool   `json:"server_disk_usage_email_notifications"`
	ServerReachable      bool   `json:"server_reachable_email_notifications"`
	ServerUnreachable    bool   `json:"server_unreachable_email_notifications"`
	ServerPatch          bool   `json:"server_patch_email_notifications"`
	TraefikOutdated      bool   `json:"traefik_outdated_email_notifications"`
	ImageVulnerabilities bool   `json:"image_vulnerabilities_email_notifications"`
	ServerAutoUpdate     bool   `json:"server_auto_update_email_notifications"`
	ResendFromAddress    string `json:"resend_from_address,omitempty"`
	ResendFromName       string `json:"resend_from_name,omitempty"`
	// DeploymentCommitDetails includes git commit details in deployment
	// emails. Coolify >= v4.5.0. Nil when the API omits the key.
	DeploymentCommitDetails *bool `json:"deployment_commit_details_email_notifications,omitempty"`
}

// UpdateEmailNotificationInput is the PATCH body for email notifications.
type UpdateEmailNotificationInput struct {
	SMTPEnabled      *bool   `json:"smtp_enabled,omitempty"`
	SMTPFromAddress  *string `json:"smtp_from_address,omitempty"`
	SMTPFromName     *string `json:"smtp_from_name,omitempty"`
	SMTPRecipients   *string `json:"smtp_recipients,omitempty"`
	SMTPHost         *string `json:"smtp_host,omitempty"`
	SMTPPort         *int    `json:"smtp_port,omitempty"`
	SMTPEncryption   *string `json:"smtp_encryption,omitempty"`
	SMTPUsername     *string `json:"smtp_username,omitempty"`
	SMTPPassword     *string `json:"smtp_password,omitempty"`
	SMTPTimeout      *int    `json:"smtp_timeout,omitempty"`
	SMTPEhloDomain   *string `json:"smtp_ehlo_domain,omitempty"`
	ResendEnabled    *bool   `json:"resend_enabled,omitempty"`
	ResendAPIKey     *string `json:"resend_api_key,omitempty"`
	UseInstanceEmail *bool   `json:"use_instance_email_settings,omitempty"`

	DeploymentSuccess       *bool   `json:"deployment_success_email_notifications,omitempty"`
	DeploymentFailure       *bool   `json:"deployment_failure_email_notifications,omitempty"`
	StatusChange            *bool   `json:"status_change_email_notifications,omitempty"`
	RestartLimitReached     *bool   `json:"restart_limit_reached_email_notifications,omitempty"`
	BackupSuccess           *bool   `json:"backup_success_email_notifications,omitempty"`
	BackupFailure           *bool   `json:"backup_failure_email_notifications,omitempty"`
	ScheduledTaskSuccess    *bool   `json:"scheduled_task_success_email_notifications,omitempty"`
	ScheduledTaskFailure    *bool   `json:"scheduled_task_failure_email_notifications,omitempty"`
	DockerCleanupSuccess    *bool   `json:"docker_cleanup_success_email_notifications,omitempty"`
	DockerCleanupFailure    *bool   `json:"docker_cleanup_failure_email_notifications,omitempty"`
	ServerDiskUsage         *bool   `json:"server_disk_usage_email_notifications,omitempty"`
	ServerReachable         *bool   `json:"server_reachable_email_notifications,omitempty"`
	ServerUnreachable       *bool   `json:"server_unreachable_email_notifications,omitempty"`
	ServerPatch             *bool   `json:"server_patch_email_notifications,omitempty"`
	TraefikOutdated         *bool   `json:"traefik_outdated_email_notifications,omitempty"`
	ImageVulnerabilities    *bool   `json:"image_vulnerabilities_email_notifications,omitempty"`
	ServerAutoUpdate        *bool   `json:"server_auto_update_email_notifications,omitempty"`
	ResendFromAddress       *string `json:"resend_from_address,omitempty"`
	ResendFromName          *string `json:"resend_from_name,omitempty"`
	DeploymentCommitDetails *bool   `json:"deployment_commit_details_email_notifications,omitempty"`
}

// TelegramNotificationSettings is the current team's Telegram notification config.
// Requires Coolify >= v4.3.0.
type TelegramNotificationSettings struct {
	ID      int    `json:"id"`
	TeamID  int    `json:"team_id"`
	Enabled bool   `json:"telegram_enabled"`
	Token   string `json:"telegram_token,omitempty"`
	ChatID  string `json:"telegram_chat_id,omitempty"`

	DeploymentSuccess    bool `json:"deployment_success_telegram_notifications"`
	DeploymentFailure    bool `json:"deployment_failure_telegram_notifications"`
	StatusChange         bool `json:"status_change_telegram_notifications"`
	RestartLimitReached  bool `json:"restart_limit_reached_telegram_notifications"`
	BackupSuccess        bool `json:"backup_success_telegram_notifications"`
	BackupFailure        bool `json:"backup_failure_telegram_notifications"`
	ScheduledTaskSuccess bool `json:"scheduled_task_success_telegram_notifications"`
	ScheduledTaskFailure bool `json:"scheduled_task_failure_telegram_notifications"`
	DockerCleanupSuccess bool `json:"docker_cleanup_success_telegram_notifications"`
	DockerCleanupFailure bool `json:"docker_cleanup_failure_telegram_notifications"`
	ServerDiskUsage      bool `json:"server_disk_usage_telegram_notifications"`
	ServerReachable      bool `json:"server_reachable_telegram_notifications"`
	ServerUnreachable    bool `json:"server_unreachable_telegram_notifications"`
	ServerPatch          bool `json:"server_patch_telegram_notifications"`
	TraefikOutdated      bool `json:"traefik_outdated_telegram_notifications"`
	ImageVulnerabilities bool `json:"image_vulnerabilities_telegram_notifications"`
	ServerAutoUpdate     bool `json:"server_auto_update_telegram_notifications"`

	ThreadDeploymentSuccess    string `json:"telegram_notifications_deployment_success_thread_id,omitempty"`
	ThreadDeploymentFailure    string `json:"telegram_notifications_deployment_failure_thread_id,omitempty"`
	ThreadStatusChange         string `json:"telegram_notifications_status_change_thread_id,omitempty"`
	ThreadRestartLimitReached  string `json:"telegram_notifications_restart_limit_reached_thread_id,omitempty"`
	ThreadBackupSuccess        string `json:"telegram_notifications_backup_success_thread_id,omitempty"`
	ThreadBackupFailure        string `json:"telegram_notifications_backup_failure_thread_id,omitempty"`
	ThreadScheduledTaskSuccess string `json:"telegram_notifications_scheduled_task_success_thread_id,omitempty"`
	ThreadScheduledTaskFailure string `json:"telegram_notifications_scheduled_task_failure_thread_id,omitempty"`
	ThreadDockerCleanupSuccess string `json:"telegram_notifications_docker_cleanup_success_thread_id,omitempty"`
	ThreadDockerCleanupFailure string `json:"telegram_notifications_docker_cleanup_failure_thread_id,omitempty"`
	ThreadServerDiskUsage      string `json:"telegram_notifications_server_disk_usage_thread_id,omitempty"`
	ThreadServerReachable      string `json:"telegram_notifications_server_reachable_thread_id,omitempty"`
	ThreadServerUnreachable    string `json:"telegram_notifications_server_unreachable_thread_id,omitempty"`
	ThreadServerPatch          string `json:"telegram_notifications_server_patch_thread_id,omitempty"`
	ThreadTraefikOutdated      string `json:"telegram_notifications_traefik_outdated_thread_id,omitempty"`
	ThreadImageVulnerabilities string `json:"telegram_notifications_image_vulnerabilities_thread_id,omitempty"`
	ThreadServerAutoUpdate     string `json:"telegram_notifications_server_auto_update_thread_id,omitempty"`
}

// UpdateTelegramNotificationInput is the PATCH body for Telegram notifications.
type UpdateTelegramNotificationInput struct {
	Enabled *bool   `json:"telegram_enabled,omitempty"`
	Token   *string `json:"telegram_token,omitempty"`
	ChatID  *string `json:"telegram_chat_id,omitempty"`

	DeploymentSuccess    *bool `json:"deployment_success_telegram_notifications,omitempty"`
	DeploymentFailure    *bool `json:"deployment_failure_telegram_notifications,omitempty"`
	StatusChange         *bool `json:"status_change_telegram_notifications,omitempty"`
	RestartLimitReached  *bool `json:"restart_limit_reached_telegram_notifications,omitempty"`
	BackupSuccess        *bool `json:"backup_success_telegram_notifications,omitempty"`
	BackupFailure        *bool `json:"backup_failure_telegram_notifications,omitempty"`
	ScheduledTaskSuccess *bool `json:"scheduled_task_success_telegram_notifications,omitempty"`
	ScheduledTaskFailure *bool `json:"scheduled_task_failure_telegram_notifications,omitempty"`
	DockerCleanupSuccess *bool `json:"docker_cleanup_success_telegram_notifications,omitempty"`
	DockerCleanupFailure *bool `json:"docker_cleanup_failure_telegram_notifications,omitempty"`
	ServerDiskUsage      *bool `json:"server_disk_usage_telegram_notifications,omitempty"`
	ServerReachable      *bool `json:"server_reachable_telegram_notifications,omitempty"`
	ServerUnreachable    *bool `json:"server_unreachable_telegram_notifications,omitempty"`
	ServerPatch          *bool `json:"server_patch_telegram_notifications,omitempty"`
	TraefikOutdated      *bool `json:"traefik_outdated_telegram_notifications,omitempty"`
	ImageVulnerabilities *bool `json:"image_vulnerabilities_telegram_notifications,omitempty"`
	ServerAutoUpdate     *bool `json:"server_auto_update_telegram_notifications,omitempty"`

	ThreadDeploymentSuccess    *string `json:"telegram_notifications_deployment_success_thread_id,omitempty"`
	ThreadDeploymentFailure    *string `json:"telegram_notifications_deployment_failure_thread_id,omitempty"`
	ThreadStatusChange         *string `json:"telegram_notifications_status_change_thread_id,omitempty"`
	ThreadRestartLimitReached  *string `json:"telegram_notifications_restart_limit_reached_thread_id,omitempty"`
	ThreadBackupSuccess        *string `json:"telegram_notifications_backup_success_thread_id,omitempty"`
	ThreadBackupFailure        *string `json:"telegram_notifications_backup_failure_thread_id,omitempty"`
	ThreadScheduledTaskSuccess *string `json:"telegram_notifications_scheduled_task_success_thread_id,omitempty"`
	ThreadScheduledTaskFailure *string `json:"telegram_notifications_scheduled_task_failure_thread_id,omitempty"`
	ThreadDockerCleanupSuccess *string `json:"telegram_notifications_docker_cleanup_success_thread_id,omitempty"`
	ThreadDockerCleanupFailure *string `json:"telegram_notifications_docker_cleanup_failure_thread_id,omitempty"`
	ThreadServerDiskUsage      *string `json:"telegram_notifications_server_disk_usage_thread_id,omitempty"`
	ThreadServerReachable      *string `json:"telegram_notifications_server_reachable_thread_id,omitempty"`
	ThreadServerUnreachable    *string `json:"telegram_notifications_server_unreachable_thread_id,omitempty"`
	ThreadServerPatch          *string `json:"telegram_notifications_server_patch_thread_id,omitempty"`
	ThreadTraefikOutdated      *string `json:"telegram_notifications_traefik_outdated_thread_id,omitempty"`
	ThreadImageVulnerabilities *string `json:"telegram_notifications_image_vulnerabilities_thread_id,omitempty"`
	ThreadServerAutoUpdate     *string `json:"telegram_notifications_server_auto_update_thread_id,omitempty"`
}

// GetEmailNotifications returns the current team's email settings. Coolify >= v4.3.0.
func (c *Client) GetEmailNotifications(ctx context.Context) (*EmailNotificationSettings, error) {
	var r EmailNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/email", nil, &r); err != nil {
		return nil, fmt.Errorf("getting email notifications: %w", err)
	}
	return &r, nil
}

// UpdateEmailNotifications updates the current team's email settings. Coolify >= v4.3.0.
func (c *Client) UpdateEmailNotifications(ctx context.Context, input UpdateEmailNotificationInput) (*EmailNotificationSettings, error) {
	if !c.SupportsSMTPEhloDomain() {
		input.SMTPEhloDomain = nil
	}
	if !c.SupportsCoolify45() {
		input.DeploymentCommitDetails = nil
	}
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	if err := c.rejectCoolify47String("resend_from_address", &input.ResendFromAddress); err != nil {
		return nil, err
	}
	if err := c.rejectCoolify47String("resend_from_name", &input.ResendFromName); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetEmailNotifications(ctx)
	}
	var r EmailNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/email", input, &r); err != nil {
		return nil, fmt.Errorf("updating email notifications: %w", err)
	}
	return &r, nil
}

// GetTelegramNotifications returns the current team's Telegram settings. Coolify >= v4.3.0.
func (c *Client) GetTelegramNotifications(ctx context.Context) (*TelegramNotificationSettings, error) {
	var r TelegramNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/telegram", nil, &r); err != nil {
		return nil, fmt.Errorf("getting telegram notifications: %w", err)
	}
	return &r, nil
}

// UpdateTelegramNotifications updates the current team's Telegram settings. Coolify >= v4.3.0.
func (c *Client) UpdateTelegramNotifications(ctx context.Context, input UpdateTelegramNotificationInput) (*TelegramNotificationSettings, error) {
	if err := c.omitCoolify47Bool(&input.ImageVulnerabilities); err != nil {
		return nil, err
	}
	if err := c.omitCoolify48Bool("server_auto_update", &input.ServerAutoUpdate); err != nil {
		return nil, err
	}
	c.omitCoolify47String(&input.ThreadImageVulnerabilities)
	if err := c.omitCoolify48String("thread_server_auto_update", &input.ThreadServerAutoUpdate); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetTelegramNotifications(ctx)
	}
	var r TelegramNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/telegram", input, &r); err != nil {
		return nil, fmt.Errorf("updating telegram notifications: %w", err)
	}
	return &r, nil
}

// minNtfyNotificationVersion is the first Coolify line with
// GET and PATCH /notifications/ntfy. That route is on v4.8.0-rc.1.
const minNtfyNotificationVersion = "4.8.0"

// NtfyNotificationSettings is the current team's Ntfy notification config.
// URL, topic, and credentials are encrypted and omitted unless the token
// can read sensitive fields. Requires Coolify >= v4.8.0.
type NtfyNotificationSettings struct {
	ID         int    `json:"id"`
	TeamID     int    `json:"team_id"`
	Enabled    bool   `json:"ntfy_enabled"`
	URL        string `json:"ntfy_url,omitempty"`
	Topic      string `json:"ntfy_topic,omitempty"`
	AuthMethod string `json:"ntfy_auth_method,omitempty"`
	Token      string `json:"ntfy_token,omitempty"`
	Username   string `json:"ntfy_username,omitempty"`
	Password   string `json:"ntfy_password,omitempty"`

	PrioritySuccess int `json:"ntfy_priority_success_events"`
	PriorityInfo    int `json:"ntfy_priority_info_events"`
	PriorityWarning int `json:"ntfy_priority_warning_events"`
	PriorityError   int `json:"ntfy_priority_error_events"`

	DeploymentSuccess    bool `json:"deployment_success_ntfy_notifications"`
	DeploymentFailure    bool `json:"deployment_failure_ntfy_notifications"`
	StatusChange         bool `json:"status_change_ntfy_notifications"`
	RestartLimitReached  bool `json:"restart_limit_reached_ntfy_notifications"`
	BackupSuccess        bool `json:"backup_success_ntfy_notifications"`
	BackupFailure        bool `json:"backup_failure_ntfy_notifications"`
	ScheduledTaskSuccess bool `json:"scheduled_task_success_ntfy_notifications"`
	ScheduledTaskFailure bool `json:"scheduled_task_failure_ntfy_notifications"`
	DockerCleanupSuccess bool `json:"docker_cleanup_success_ntfy_notifications"`
	DockerCleanupFailure bool `json:"docker_cleanup_failure_ntfy_notifications"`
	ServerDiskUsage      bool `json:"server_disk_usage_ntfy_notifications"`
	ServerReachable      bool `json:"server_reachable_ntfy_notifications"`
	ServerUnreachable    bool `json:"server_unreachable_ntfy_notifications"`
	ServerPatch          bool `json:"server_patch_ntfy_notifications"`
	ServerAutoUpdate     bool `json:"server_auto_update_ntfy_notifications"`
	TraefikOutdated      bool `json:"traefik_outdated_ntfy_notifications"`
	ImageVulnerabilities bool `json:"image_vulnerabilities_ntfy_notifications"`
}

// UpdateNtfyNotificationInput is the PATCH body for Ntfy notifications.
type UpdateNtfyNotificationInput struct {
	Enabled    *bool   `json:"ntfy_enabled,omitempty"`
	URL        *string `json:"ntfy_url,omitempty"`
	Topic      *string `json:"ntfy_topic,omitempty"`
	AuthMethod *string `json:"ntfy_auth_method,omitempty"`
	Token      *string `json:"ntfy_token,omitempty"`
	Username   *string `json:"ntfy_username,omitempty"`
	Password   *string `json:"ntfy_password,omitempty"`

	PrioritySuccess *int `json:"ntfy_priority_success_events,omitempty"`
	PriorityInfo    *int `json:"ntfy_priority_info_events,omitempty"`
	PriorityWarning *int `json:"ntfy_priority_warning_events,omitempty"`
	PriorityError   *int `json:"ntfy_priority_error_events,omitempty"`

	DeploymentSuccess    *bool `json:"deployment_success_ntfy_notifications,omitempty"`
	DeploymentFailure    *bool `json:"deployment_failure_ntfy_notifications,omitempty"`
	StatusChange         *bool `json:"status_change_ntfy_notifications,omitempty"`
	RestartLimitReached  *bool `json:"restart_limit_reached_ntfy_notifications,omitempty"`
	BackupSuccess        *bool `json:"backup_success_ntfy_notifications,omitempty"`
	BackupFailure        *bool `json:"backup_failure_ntfy_notifications,omitempty"`
	ScheduledTaskSuccess *bool `json:"scheduled_task_success_ntfy_notifications,omitempty"`
	ScheduledTaskFailure *bool `json:"scheduled_task_failure_ntfy_notifications,omitempty"`
	DockerCleanupSuccess *bool `json:"docker_cleanup_success_ntfy_notifications,omitempty"`
	DockerCleanupFailure *bool `json:"docker_cleanup_failure_ntfy_notifications,omitempty"`
	ServerDiskUsage      *bool `json:"server_disk_usage_ntfy_notifications,omitempty"`
	ServerReachable      *bool `json:"server_reachable_ntfy_notifications,omitempty"`
	ServerUnreachable    *bool `json:"server_unreachable_ntfy_notifications,omitempty"`
	ServerPatch          *bool `json:"server_patch_ntfy_notifications,omitempty"`
	ServerAutoUpdate     *bool `json:"server_auto_update_ntfy_notifications,omitempty"`
	TraefikOutdated      *bool `json:"traefik_outdated_ntfy_notifications,omitempty"`
	ImageVulnerabilities *bool `json:"image_vulnerabilities_ntfy_notifications,omitempty"`
}

func (c *Client) requireNtfy() error {
	if c == nil || strings.TrimSpace(c.CoolifyVersion) == "" {
		return nil
	}
	if IsVersionAtLeast(c.CoolifyVersion, minNtfyNotificationVersion) {
		return nil
	}
	return fmt.Errorf("ntfy notifications require Coolify >= %s (server reported %s)", minNtfyNotificationVersion, c.CoolifyVersion)
}

// GetNtfyNotifications returns the current team's Ntfy settings.
// Requires Coolify >= v4.8.0.
func (c *Client) GetNtfyNotifications(ctx context.Context) (*NtfyNotificationSettings, error) {
	if err := c.requireNtfy(); err != nil {
		return nil, err
	}
	var r NtfyNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/ntfy", nil, &r); err != nil {
		return nil, fmt.Errorf("getting ntfy notifications: %w", err)
	}
	return &r, nil
}

// UpdateNtfyNotifications updates the current team's Ntfy settings.
// Requires Coolify >= v4.8.0.
func (c *Client) UpdateNtfyNotifications(ctx context.Context, input UpdateNtfyNotificationInput) (*NtfyNotificationSettings, error) {
	if err := c.requireNtfy(); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetNtfyNotifications(ctx)
	}
	var r NtfyNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/ntfy", input, &r); err != nil {
		return nil, fmt.Errorf("updating ntfy notifications: %w", err)
	}
	return &r, nil
}

// minGotifyNotificationVersion is the gate string IsVersionAtLeast uses for
// preview 4.8.0-rc.1. The controller is on Coolify next, not on stable 4.7.11.
const minGotifyNotificationVersion = "4.8.0"

// GotifyNotificationSettings is the current team's Gotify notification config.
// URL and token are encrypted and omitted unless the token can read sensitive
// fields. The routes exist on Coolify next (preview 4.8.0-rc.1). Stable 4.7.11
// returns 404.
type GotifyNotificationSettings struct {
	ID      int    `json:"id"`
	TeamID  int    `json:"team_id"`
	Enabled bool   `json:"gotify_enabled"`
	URL     string `json:"gotify_url,omitempty"`
	Token   string `json:"gotify_token,omitempty"`

	DeploymentSuccess    bool `json:"deployment_success_gotify_notifications"`
	DeploymentFailure    bool `json:"deployment_failure_gotify_notifications"`
	StatusChange         bool `json:"status_change_gotify_notifications"`
	RestartLimitReached  bool `json:"restart_limit_reached_gotify_notifications"`
	BackupSuccess        bool `json:"backup_success_gotify_notifications"`
	BackupFailure        bool `json:"backup_failure_gotify_notifications"`
	ScheduledTaskSuccess bool `json:"scheduled_task_success_gotify_notifications"`
	ScheduledTaskFailure bool `json:"scheduled_task_failure_gotify_notifications"`
	DockerCleanupSuccess bool `json:"docker_cleanup_success_gotify_notifications"`
	DockerCleanupFailure bool `json:"docker_cleanup_failure_gotify_notifications"`
	ServerDiskUsage      bool `json:"server_disk_usage_gotify_notifications"`
	ServerReachable      bool `json:"server_reachable_gotify_notifications"`
	ServerUnreachable    bool `json:"server_unreachable_gotify_notifications"`
	ServerPatch          bool `json:"server_patch_gotify_notifications"`
	ServerAutoUpdate     bool `json:"server_auto_update_gotify_notifications"`
	TraefikOutdated      bool `json:"traefik_outdated_gotify_notifications"`
	ImageVulnerabilities bool `json:"image_vulnerabilities_gotify_notifications"`
}

// UpdateGotifyNotificationInput is the PATCH body for Gotify notifications.
type UpdateGotifyNotificationInput struct {
	Enabled *bool   `json:"gotify_enabled,omitempty"`
	URL     *string `json:"gotify_url,omitempty"`
	Token   *string `json:"gotify_token,omitempty"`

	DeploymentSuccess    *bool `json:"deployment_success_gotify_notifications,omitempty"`
	DeploymentFailure    *bool `json:"deployment_failure_gotify_notifications,omitempty"`
	StatusChange         *bool `json:"status_change_gotify_notifications,omitempty"`
	RestartLimitReached  *bool `json:"restart_limit_reached_gotify_notifications,omitempty"`
	BackupSuccess        *bool `json:"backup_success_gotify_notifications,omitempty"`
	BackupFailure        *bool `json:"backup_failure_gotify_notifications,omitempty"`
	ScheduledTaskSuccess *bool `json:"scheduled_task_success_gotify_notifications,omitempty"`
	ScheduledTaskFailure *bool `json:"scheduled_task_failure_gotify_notifications,omitempty"`
	DockerCleanupSuccess *bool `json:"docker_cleanup_success_gotify_notifications,omitempty"`
	DockerCleanupFailure *bool `json:"docker_cleanup_failure_gotify_notifications,omitempty"`
	ServerDiskUsage      *bool `json:"server_disk_usage_gotify_notifications,omitempty"`
	ServerReachable      *bool `json:"server_reachable_gotify_notifications,omitempty"`
	ServerUnreachable    *bool `json:"server_unreachable_gotify_notifications,omitempty"`
	ServerPatch          *bool `json:"server_patch_gotify_notifications,omitempty"`
	ServerAutoUpdate     *bool `json:"server_auto_update_gotify_notifications,omitempty"`
	TraefikOutdated      *bool `json:"traefik_outdated_gotify_notifications,omitempty"`
	ImageVulnerabilities *bool `json:"image_vulnerabilities_gotify_notifications,omitempty"`
}

func (c *Client) requireGotify() error {
	if c == nil || strings.TrimSpace(c.CoolifyVersion) == "" {
		return nil
	}
	if IsVersionAtLeast(c.CoolifyVersion, minGotifyNotificationVersion) {
		return nil
	}
	return fmt.Errorf("gotify notifications require Coolify preview / next (4.8.0-rc.1 or newer; server reported %s). Stable 4.7.11 returns 404. The provider does not call GET or PATCH /notifications/gotify", c.CoolifyVersion)
}

// GetGotifyNotifications returns the current team's Gotify settings.
// Preview / next only. Stable 4.7.11 returns 404 and is refused before HTTP.
func (c *Client) GetGotifyNotifications(ctx context.Context) (*GotifyNotificationSettings, error) {
	if err := c.requireGotify(); err != nil {
		return nil, err
	}
	var r GotifyNotificationSettings
	if err := c.do(ctx, http.MethodGet, "/api/v1/notifications/gotify", nil, &r); err != nil {
		return nil, fmt.Errorf("getting gotify notifications: %w", err)
	}
	return &r, nil
}

// UpdateGotifyNotifications updates the current team's Gotify settings.
// Preview / next only. An empty body becomes a GET.
func (c *Client) UpdateGotifyNotifications(ctx context.Context, input UpdateGotifyNotificationInput) (*GotifyNotificationSettings, error) {
	if err := c.requireGotify(); err != nil {
		return nil, err
	}
	if jsonObjectEmpty(input) {
		return c.GetGotifyNotifications(ctx)
	}
	var r GotifyNotificationSettings
	if err := c.do(ctx, http.MethodPatch, "/api/v1/notifications/gotify", input, &r); err != nil {
		return nil, fmt.Errorf("updating gotify notifications: %w", err)
	}
	return &r, nil
}

// supportsCoolify48Field is false when the version is empty or below 4.8.0.
// Empty must not send these keys: a 4.7 server returns 422.
// SupportsCoolify48 reports whether v4.8 notification fields can be sent.
// An empty version is false so a 4.7 server is not sent keys it rejects.
func (c *Client) SupportsCoolify48() bool {
	if c == nil || strings.TrimSpace(c.CoolifyVersion) == "" {
		return false
	}
	return IsVersionAtLeast(c.CoolifyVersion, "4.8.0")
}

func (c *Client) omitCoolify48Bool(name string, v **bool) error {
	if v == nil || *v == nil || c.SupportsCoolify48() {
		return nil
	}
	if **v {
		ver := c.CoolifyVersion
		if ver == "" {
			ver = "unknown"
		}
		return fmt.Errorf("this Coolify instance (%s) does not accept %s (added in Coolify v4.8.0). Remove %s, or upgrade Coolify before setting it to true", ver, name, name)
	}
	*v = nil
	return nil
}

func (c *Client) omitCoolify48String(name string, v **string) error {
	if v == nil || *v == nil || c.SupportsCoolify48() {
		return nil
	}
	if strings.TrimSpace(**v) != "" {
		ver := c.CoolifyVersion
		if ver == "" {
			ver = "unknown"
		}
		return fmt.Errorf("this Coolify instance (%s) does not accept %s (added in Coolify v4.8.0). Remove %s, or upgrade Coolify", ver, name, name)
	}
	*v = nil
	return nil
}

// omitCoolify47Bool drops image_vulnerabilities on Coolify before v4.7.0.
// true is an error: the server will not send those notifications, so keeping
// true in state would hide that. false is omitted because it matches the
// absence of the feature.
func (c *Client) omitCoolify47Bool(v **bool) error {
	if v == nil || *v == nil || c == nil || c.SupportsCoolify47() {
		return nil
	}
	if **v {
		ver := c.CoolifyVersion
		if ver == "" {
			ver = "unknown"
		}
		return fmt.Errorf("this Coolify instance (%s) does not accept image_vulnerabilities (added in Coolify v4.7.0). Coolify will not send those notifications. Remove image_vulnerabilities, or upgrade Coolify before setting it to true", ver)
	}
	*v = nil
	return nil
}

func (c *Client) omitCoolify47String(v **string) {
	if v != nil && !c.SupportsCoolify47() {
		*v = nil
	}
}

// rejectCoolify47String fails the write when a v4.7 sender field is set on
// an older instance. Coolify would keep the previous sender, so storing the
// new value would show a from address the mail does not use.
func (c *Client) rejectCoolify47String(field string, v **string) error {
	if v == nil || *v == nil || c == nil || c.SupportsCoolify47() {
		return nil
	}
	if strings.TrimSpace(**v) == "" {
		*v = nil
		return nil
	}
	ver := c.CoolifyVersion
	if ver == "" {
		ver = "unknown"
	}
	return fmt.Errorf("this Coolify instance (%s) does not accept %s (added in Coolify v4.7.0). Remove %s, or upgrade Coolify before setting it", ver, field, field)
}

// NotificationUpdateJSONTags returns JSON keys on Update*NotificationInput for
// the given Coolify channel name (email, discord, slack, telegram, pushover,
// webhook). Used by spectest write coverage against channelConfig rules.
func NotificationUpdateJSONTags(channel string) map[string]struct{} {
	switch channel {
	case "email":
		return jsonTagsFromValue(UpdateEmailNotificationInput{})
	case "discord":
		return jsonTagsFromValue(UpdateDiscordNotificationInput{})
	case "slack":
		return jsonTagsFromValue(UpdateSlackNotificationInput{})
	case "telegram":
		return jsonTagsFromValue(UpdateTelegramNotificationInput{})
	case "pushover":
		return jsonTagsFromValue(UpdatePushoverNotificationInput{})
	case "webhook":
		return jsonTagsFromValue(UpdateWebhookNotificationInput{})
	default:
		return nil
	}
}

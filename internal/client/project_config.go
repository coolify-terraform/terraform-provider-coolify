package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// ProjectConfigLink is a coolify.json link.
type ProjectConfigLink struct {
	UUID                    string            `json:"uuid"`
	Mode                    string            `json:"mode"`
	Project                 string            `json:"project"`
	Environment             string            `json:"environment"`
	EnvironmentUUID         string            `json:"environment_uuid"`
	Repository              string            `json:"repository"`
	Branch                  string            `json:"branch"`
	FilePath                string            `json:"file_path"`
	ServerUUID              string            `json:"server_uuid"`
	DestinationUUID         string            `json:"destination_uuid"`
	AutoApply               bool              `json:"auto_apply"`
	SuspendedAt             *string           `json:"suspended_at"`
	LastAppliedRevisionUUID *string           `json:"last_applied_revision_uuid"`
	CreatedAt               string            `json:"created_at"`
	WebhookSecret           string            `json:"webhook_secret"`
	WebhookURLs             map[string]string `json:"webhook_urls"`
}

// CreateProjectConfigLinkInput is POST /config/links.
type CreateProjectConfigLinkInput struct {
	Project         string `json:"project"`
	Environment     string `json:"environment"`
	Mode            string `json:"mode"`
	AutoApply       *bool  `json:"auto_apply,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Branch          string `json:"branch,omitempty"`
	FilePath        string `json:"file_path,omitempty"`
	SourceType      string `json:"source_type,omitempty"`
	SourceUUID      string `json:"source_uuid,omitempty"`
	ServerUUID      string `json:"server_uuid,omitempty"`
	DestinationUUID string `json:"destination_uuid,omitempty"`
}

// UpdateProjectConfigLinkInput is PATCH /config/links/{uuid}.
// Only auto_apply, server_uuid, and destination_uuid are accepted.
type UpdateProjectConfigLinkInput struct {
	AutoApply       *bool   `json:"auto_apply,omitempty"`
	ServerUUID      *string `json:"server_uuid,omitempty"`
	DestinationUUID *string `json:"destination_uuid,omitempty"`
}

// ProjectConfigRevision is one coolify.json revision.
type ProjectConfigRevision struct {
	UUID       string          `json:"uuid"`
	Trigger    string          `json:"trigger"`
	CommitSHA  string          `json:"commit_sha"`
	FileHash   string          `json:"file_hash"`
	Status     string          `json:"status"`
	Error      *string         `json:"error"`
	Plan       json.RawMessage `json:"plan"`
	ApprovedAt *string         `json:"approved_at"`
	AppliedAt  *string         `json:"applied_at"`
	CreatedAt  string          `json:"created_at"`
}

// ProjectConfigTemplateInput is the git source for a template plan or create.
type ProjectConfigTemplateInput struct {
	Repository      string `json:"repository"`
	Branch          string `json:"branch"`
	FilePath        string `json:"file_path,omitempty"`
	SourceType      string `json:"source_type"`
	SourceUUID      string `json:"source_uuid,omitempty"`
	ServerUUID      string `json:"server_uuid"`
	DestinationUUID string `json:"destination_uuid,omitempty"`
	Commit          string `json:"commit,omitempty"`
}

// ProjectConfigCreatedResource is one resource a template create made.
type ProjectConfigCreatedResource struct {
	UUID string `json:"uuid"`
	Type string `json:"type"`
	Name string `json:"name"`
}

func (c *Client) CreateProjectConfigLink(ctx context.Context, input CreateProjectConfigLinkInput) (*ProjectConfigLink, error) {
	if err := c.requireCoolify48("project config link"); err != nil {
		return nil, err
	}
	var out ProjectConfigLink
	if err := c.doWithStatus(ctx, http.MethodPost, "/api/v1/config/links", input, &out, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating project config link: %w", err)
	}
	return &out, nil
}

func (c *Client) GetProjectConfigLink(ctx context.Context, uuid string) (*ProjectConfigLink, error) {
	if err := c.requireCoolify48("project config link"); err != nil {
		return nil, err
	}
	var out ProjectConfigLink
	path := "/api/v1/config/links/" + url.PathEscape(uuid)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, fmt.Errorf("getting project config link %s: %w", uuid, err)
	}
	return &out, nil
}

func (c *Client) UpdateProjectConfigLink(ctx context.Context, uuid string, input UpdateProjectConfigLinkInput) (*ProjectConfigLink, error) {
	if err := c.requireCoolify48("project config link"); err != nil {
		return nil, err
	}
	var out ProjectConfigLink
	path := "/api/v1/config/links/" + url.PathEscape(uuid)
	if err := c.do(ctx, http.MethodPatch, path, input, &out); err != nil {
		return nil, fmt.Errorf("updating project config link %s: %w", uuid, err)
	}
	return &out, nil
}

func (c *Client) DeleteProjectConfigLink(ctx context.Context, uuid string) error {
	if err := c.requireCoolify48("project config link"); err != nil {
		return err
	}
	path := "/api/v1/config/links/" + url.PathEscape(uuid)
	if err := c.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return fmt.Errorf("deleting project config link %s: %w", uuid, err)
	}
	return nil
}

func (c *Client) SuspendProjectConfigLink(ctx context.Context, uuid string) (*ProjectConfigLink, error) {
	if err := c.requireCoolify48("project config suspend"); err != nil {
		return nil, err
	}
	var out ProjectConfigLink
	path := "/api/v1/config/links/" + url.PathEscape(uuid) + "/suspend"
	if err := c.do(ctx, http.MethodPost, path, map[string]any{}, &out); err != nil {
		return nil, fmt.Errorf("suspending project config link %s: %w", uuid, err)
	}
	return &out, nil
}

// ResumeProjectConfigLink resumes a link. confirm sends confirm=1, which applies the latest file.
// The response shape depends on confirm, so the raw JSON is returned.
func (c *Client) ResumeProjectConfigLink(ctx context.Context, uuid string, confirm bool) (json.RawMessage, error) {
	if err := c.requireCoolify48("project config resume"); err != nil {
		return nil, err
	}
	path := "/api/v1/config/links/" + url.PathEscape(uuid) + "/resume"
	if confirm {
		path += "?confirm=1"
	}
	var out json.RawMessage
	if err := c.do(ctx, http.MethodPost, path, map[string]any{}, &out); err != nil {
		return nil, fmt.Errorf("resuming project config link %s: %w", uuid, err)
	}
	return out, nil
}

func (c *Client) ListProjectConfigRevisions(ctx context.Context, linkUUID string) ([]ProjectConfigRevision, error) {
	if err := c.requireCoolify48("project config revisions"); err != nil {
		return nil, err
	}
	var out []ProjectConfigRevision
	path := "/api/v1/config/links/" + url.PathEscape(linkUUID) + "/revisions"
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, fmt.Errorf("listing project config revisions %s: %w", linkUUID, err)
	}
	return out, nil
}

func (c *Client) ExportEnvironmentConfig(ctx context.Context, environmentUUID string) (json.RawMessage, error) {
	return c.exportConfig(ctx, "environment config export", "/api/v1/environments/"+url.PathEscape(environmentUUID)+"/config/export", environmentUUID)
}

func (c *Client) ExportApplicationConfig(ctx context.Context, applicationUUID string) (json.RawMessage, error) {
	return c.exportConfig(ctx, "application config export", "/api/v1/applications/"+url.PathEscape(applicationUUID)+"/config/export", applicationUUID)
}

func (c *Client) exportConfig(ctx context.Context, feature, path, id string) (json.RawMessage, error) {
	if err := c.requireCoolify48(feature); err != nil {
		return nil, err
	}
	var out json.RawMessage
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, fmt.Errorf("exporting %s %s: %w", feature, id, err)
	}
	return out, nil
}

func (c *Client) PlanEnvironmentConfig(ctx context.Context, environmentUUID, file string) (json.RawMessage, error) {
	if err := c.requireCoolify48("project config plan"); err != nil {
		return nil, err
	}
	var out json.RawMessage
	path := "/api/v1/environments/" + url.PathEscape(environmentUUID) + "/config/plan"
	if err := c.do(ctx, http.MethodPost, path, map[string]string{"file": file}, &out); err != nil {
		return nil, fmt.Errorf("planning environment config %s: %w", environmentUUID, err)
	}
	return out, nil
}

func (c *Client) PlanProjectConfigTemplate(ctx context.Context, environmentUUID string, input ProjectConfigTemplateInput) (json.RawMessage, error) {
	if err := c.requireCoolify48("project config template plan"); err != nil {
		return nil, err
	}
	input.Commit = ""
	var out json.RawMessage
	path := "/api/v1/environments/" + url.PathEscape(environmentUUID) + "/config/template/plan"
	if err := c.do(ctx, http.MethodPost, path, input, &out); err != nil {
		return nil, fmt.Errorf("planning project config template %s: %w", environmentUUID, err)
	}
	return out, nil
}

func (c *Client) CreateProjectConfigTemplate(ctx context.Context, environmentUUID string, input ProjectConfigTemplateInput) ([]ProjectConfigCreatedResource, error) {
	if err := c.requireCoolify48("project config template"); err != nil {
		return nil, err
	}
	var out struct {
		Resources []ProjectConfigCreatedResource `json:"resources"`
	}
	path := "/api/v1/environments/" + url.PathEscape(environmentUUID) + "/config/template"
	if err := c.doWithStatus(ctx, http.MethodPost, path, input, &out, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("creating project config template %s: %w", environmentUUID, err)
	}
	return out.Resources, nil
}

func (c *Client) ApplyProjectConfig(ctx context.Context, linkUUID, file string, sendFile bool) (*ProjectConfigRevision, error) {
	if err := c.requireCoolify48("project config apply"); err != nil {
		return nil, err
	}
	var body any
	if sendFile {
		body = map[string]string{"file": file}
	} else {
		body = map[string]any{}
	}
	var out ProjectConfigRevision
	path := "/api/v1/config/links/" + url.PathEscape(linkUUID) + "/apply"
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return nil, fmt.Errorf("applying project config %s: %w", linkUUID, err)
	}
	return &out, nil
}

func (c *Client) ApproveProjectConfigRevision(ctx context.Context, revisionUUID string, deleteData []string) (*ProjectConfigRevision, error) {
	body := map[string]any{}
	if deleteData != nil {
		body["delete_data"] = deleteData
	}
	return c.revisionAction(ctx, revisionUUID, "approve", body)
}

func (c *Client) ReleaseProjectConfigRevision(ctx context.Context, revisionUUID string) (*ProjectConfigRevision, error) {
	return c.revisionAction(ctx, revisionUUID, "release", map[string]any{})
}

func (c *Client) RetryProjectConfigRevision(ctx context.Context, revisionUUID string) (*ProjectConfigRevision, error) {
	return c.revisionAction(ctx, revisionUUID, "retry", map[string]any{})
}

func (c *Client) revisionAction(ctx context.Context, revisionUUID, action string, body any) (*ProjectConfigRevision, error) {
	if err := c.requireCoolify48("project config " + action); err != nil {
		return nil, err
	}
	var out ProjectConfigRevision
	path := "/api/v1/config/revisions/" + url.PathEscape(revisionUUID) + "/" + action
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return nil, fmt.Errorf("%s project config revision %s: %w", action, revisionUUID, err)
	}
	return &out, nil
}

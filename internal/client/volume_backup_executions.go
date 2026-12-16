package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// VolumeBackupExecutionList is one page of GET
// /{parent}/{uuid}/storages/{storage_uuid}/backups/executions.
// The route exists on Coolify main after tag v4.7.11. next removes it.
type VolumeBackupExecutionList struct {
	UUID            string                  `json:"uuid"`
	StorageUUID     string                  `json:"storage_uuid"`
	MessageIncluded bool                    `json:"message_included"`
	Executions      []VolumeBackupExecution `json:"executions"`
	Page            int64                   `json:"page"`
	PerPage         int64                   `json:"per_page"`
	Total           int64                   `json:"total"`
}

// VolumeBackupExecution is one storage backup run. Size, filename, upload
// flags, finished_at, and message are nullable. Message is present only when
// the token can read sensitive fields.
type VolumeBackupExecution struct {
	UUID                string  `json:"uuid"`
	Status              string  `json:"status"`
	Size                *int64  `json:"size"`
	Filename            *string `json:"filename"`
	S3Uploaded          *bool   `json:"s3_uploaded"`
	LocalStorageDeleted bool    `json:"local_storage_deleted"`
	S3StorageDeleted    bool    `json:"s3_storage_deleted"`
	CreatedAt           string  `json:"created_at"`
	FinishedAt          *string `json:"finished_at"`
	Message             *string `json:"message"`
}

// ListVolumeBackupExecutions reads one page of storage backup runs.
// page and perPage nil omit those query keys. A version that parses as
// 4.8.0 or newer is refused before HTTP. An unmatched 404 is a missing
// route, not a missing object.
func (c *Client) ListVolumeBackupExecutions(ctx context.Context, parentType, parentUUID, storageUUID string, page, perPage *int64) (*VolumeBackupExecutionList, error) {
	if !c.SupportsVolumeBackupExecutionsList() {
		ver := ""
		if c != nil {
			ver = c.CoolifyVersion
		}
		return nil, volumeBackupExecutionsRemoved(ver)
	}
	if err := validateParentType(parentType); err != nil {
		return nil, fmt.Errorf("listing volume backup executions: %w", err)
	}
	if parentUUID == "" || storageUUID == "" {
		return nil, fmt.Errorf("listing volume backup executions: parent and storage uuid are required")
	}
	path := volumeBackupExecutionsPath(parentType, parentUUID, storageUUID, page, perPage)
	status, body, err := c.getStatusBody(ctx, http.MethodGet, path)
	if err != nil {
		return nil, fmt.Errorf("listing volume backup executions for %s %s storage %s: %w", parentType, parentUUID, storageUUID, err)
	}
	if status == http.StatusNotFound {
		return nil, classifyVolumeBackupExecution404(c.CoolifyVersion, parentType, parentUUID, storageUUID, body)
	}
	if status < 200 || status >= 300 {
		apiErr := &APIStatusError{Status: status, Message: extractAPIMessage(body)}
		return nil, fmt.Errorf("api error (status %d) for GET %s: %w", status, path, apiErr)
	}
	var out VolumeBackupExecutionList
	if err := finishSuccessBody(http.MethodGet, path, status, body, &out); err != nil {
		return nil, fmt.Errorf("listing volume backup executions for %s %s storage %s: %w", parentType, parentUUID, storageUUID, err)
	}
	return &out, nil
}

func volumeBackupExecutionsPath(parentType, parentUUID, storageUUID string, page, perPage *int64) string {
	path := fmt.Sprintf("/api/v1/%s/%s/storages/%s/backups/executions",
		parentType, url.PathEscape(parentUUID), url.PathEscape(storageUUID))
	q := url.Values{}
	if page != nil {
		q.Set("page", strconv.FormatInt(*page, 10))
	}
	if perPage != nil {
		q.Set("per_page", strconv.FormatInt(*perPage, 10))
	}
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return path
}

func classifyVolumeBackupExecution404(version, parentType, parentUUID, storageUUID string, body []byte) error {
	msg := strings.ToLower(extractAPIMessage(body))
	if isVolumeBackupExecutionObjectMissing(msg) {
		nf := &NotFoundError{Message: extractAPIMessage(body)}
		return fmt.Errorf("listing volume backup executions for %s %s storage %s: %w", parentType, parentUUID, storageUUID, nf)
	}
	return fmt.Errorf("listing volume backup executions for %s %s storage %s: %w", parentType, parentUUID, storageUUID, volumeBackupExecutionsAbsent(version))
}

func isVolumeBackupExecutionObjectMissing(msgLower string) bool {
	for _, needle := range []string{
		"resource not found",
		"storage not found",
		"storage backup schedule not found",
	} {
		if strings.Contains(msgLower, needle) {
			return true
		}
	}
	return false
}

func volumeBackupExecutionsRemoved(version string) error {
	if strings.TrimSpace(version) == "" {
		version = "unknown"
	}
	return fmt.Errorf("storage backup execution list was removed on Coolify next (preview 4.8.0-rc.1 and newer; server reported %s). The provider does not call GET .../backups/executions", version)
}

func volumeBackupExecutionsAbsent(version string) error {
	if strings.TrimSpace(version) == "" {
		version = "unknown"
	}
	return fmt.Errorf("this Coolify build does not serve the storage backup execution list; git tag v4.7.11 and older do not; current main that still reports 4.7.11 does; server reported %s", version)
}

func (c *Client) getStatusBody(ctx context.Context, method, path string) (int, []byte, error) {
	ctx = withRequestMethod(ctx, method)
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("creating request for %s %s: %w", method, path, err)
	}
	c.setCommonHeaders(req)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, wrapHTTPDoError(method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readLimitedBody(resp.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("reading response: %w", err)
	}
	return resp.StatusCode, body, nil
}

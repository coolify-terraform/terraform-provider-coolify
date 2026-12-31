package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// ApplicationFileStorage is one file_storages row. It is not client.Storage.
// Adding fs_path to Storage would change the merged list coolify_storage reads.
type ApplicationFileStorage struct {
	UUID                   string `json:"uuid"`
	FsPath                 string `json:"fs_path"`
	MountPath              string `json:"mount_path"`
	IsDirectory            bool   `json:"is_directory"`
	IsHostFile             bool   `json:"is_host_file"`
	IsPreviewSuffixEnabled *bool  `json:"is_preview_suffix_enabled,omitempty"`
}

// CreateDirectoryMountInput is the POST body for an application directory mount.
// name is absent: Coolify rejects name for type=file, and a zero Name on
// CreateStorageInput would be sent as "".
type CreateDirectoryMountInput struct {
	Type        string `json:"type"`
	MountPath   string `json:"mount_path"`
	IsDirectory bool   `json:"is_directory"`
	FsPath      string `json:"fs_path"`
}

// UpdateDirectoryMountInput is the PATCH body. fs_path and is_directory are
// not updatable. name, host_path, and content are not sent.
type UpdateDirectoryMountInput struct {
	UUID                   string  `json:"uuid"`
	Type                   string  `json:"type"`
	MountPath              *string `json:"mount_path,omitempty"`
	IsPreviewSuffixEnabled *bool   `json:"is_preview_suffix_enabled,omitempty"`
}

type applicationFileStorageList struct {
	FileStorages []ApplicationFileStorage `json:"file_storages"`
}

func applicationStoragesPath(appUUID string) string {
	return fmt.Sprintf("/api/v1/applications/%s/storages", url.PathEscape(appUUID))
}

// ListApplicationFileStorages decodes only file_storages. The list cache stores
// raw JSON, so this can share the path ListStorages uses.
func (c *Client) ListApplicationFileStorages(ctx context.Context, appUUID string) ([]ApplicationFileStorage, error) {
	var wrap applicationFileStorageList
	path := applicationStoragesPath(appUUID)
	if err := c.doCachedList(ctx, path, &wrap); err != nil {
		return nil, fmt.Errorf("listing file storages for application %s: %w", appUUID, err)
	}
	return wrap.FileStorages, nil
}

// CreateDirectoryMount POSTs a type=file directory mount and returns its UUID.
func (c *Client) CreateDirectoryMount(ctx context.Context, appUUID string, input CreateDirectoryMountInput) (string, error) {
	var resp CreateStorageResponse
	path := applicationStoragesPath(appUUID)
	if err := c.doWithStatus(ctx, http.MethodPost, path, input, &resp, http.StatusCreated); err != nil {
		return "", fmt.Errorf("creating directory mount on application %s: %w", appUUID, err)
	}
	c.listCache.invalidate(path)
	return resp.UUID, nil
}

// UpdateDirectoryMount PATCHes mount_path and is_preview_suffix_enabled.
func (c *Client) UpdateDirectoryMount(ctx context.Context, appUUID string, input UpdateDirectoryMountInput) error {
	path := applicationStoragesPath(appUUID)
	if err := c.do(ctx, http.MethodPatch, path, input, nil); err != nil {
		return fmt.Errorf("updating directory mount %s on application %s: %w", input.UUID, appUUID, err)
	}
	c.listCache.invalidate(path)
	return nil
}

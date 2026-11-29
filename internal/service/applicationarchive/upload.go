package applicationarchive

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
)

const maxArchiveBytes int64 = 1 << 30

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func newUploadID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// stageArchive uploads a local archive. A 409 from the direct upload falls back to the presigned S3 URL.
// The returned SHA is the Coolify site version when the direct upload finished, otherwise empty.
func stageArchive(ctx context.Context, c *client.Client, archivePath, applicationUUID string) (uploadID, sha string, err error) {
	info, err := os.Stat(archivePath)
	if err != nil {
		return "", "", fmt.Errorf("reading archive: %w", err)
	}
	if info.Size() > maxArchiveBytes {
		return "", "", fmt.Errorf("archive is larger than 1 GiB")
	}
	uploadID, err = newUploadID()
	if err != nil {
		return "", "", err
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return "", "", fmt.Errorf("reading archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	uploaded, err := c.UploadStaticArchive(ctx, uploadID, applicationUUID, filepath.Base(archivePath), f)
	if err == nil {
		return uploaded.UploadID, uploaded.SHA, nil
	}
	if !client.IsConflict(err) {
		return "", "", err
	}
	prepared, err := c.PrepareStaticArchiveS3(ctx, applicationUUID)
	if err != nil {
		return "", "", err
	}
	body, err := os.Open(archivePath)
	if err != nil {
		return "", "", fmt.Errorf("reading archive: %w", err)
	}
	defer func() { _ = body.Close() }()
	if err := putPresigned(ctx, prepared.URL, prepared.Headers, body, info.Size()); err != nil {
		return "", "", err
	}
	return prepared.UploadID, "", nil
}

func putPresigned(ctx context.Context, target string, headers map[string]string, body io.Reader, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, body)
	if err != nil {
		return fmt.Errorf("creating presigned upload: %w", err)
	}
	req.ContentLength = size
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("uploading archive to presigned url: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("presigned upload returned status %d: %s", resp.StatusCode, string(msg))
	}
	return nil
}

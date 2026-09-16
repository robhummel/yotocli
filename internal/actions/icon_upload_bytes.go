package actions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"

	"github.com/vgaro/yotocli/pkg/yoto"
)

// UploadIconBytes uploads raw icon image bytes (e.g. from an Icon interface) to Yoto.
// It checks the local SHA-256 icon cache/index first; if an icon with the exact
// same image data has already been cached/indexed under the "yoto" provider, it returns
// the existing Yoto Icon ID without re-uploading.
// Returns the Yoto Icon ID (e.g. media ID).
func UploadIconBytes(client *yoto.Client, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("icon data is empty")
	}

	hash := sha256.Sum256(data)
	shaHex := hex.EncodeToString(hash[:])

	cache, err := GetDefaultIconCache()
	if err == nil && cache != nil {
		if existingID, provider, found := cache.FindBySHA256(shaHex); found && provider == "yoto" {
			slog.Info("Icon with matching sha256 already exists on Yoto, skipping upload", "id", existingID, "sha256", shaHex)
			return existingID, nil
		}
	}

	tmpFile, err := os.CreateTemp("", "yoto-icon-upload-*.png")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file for icon upload: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("failed to write temp icon: %w", err)
	}
	tmpFile.Close()

	slog.Info("Uploading icon bytes to Yoto", "sha256", shaHex)
	newID, err := client.UploadIcon(tmpPath)
	if err != nil {
		return "", err
	}

	if cache != nil {
		if err := cache.StoreCached("yoto", newID, data); err != nil {
			slog.Warn("Failed to cache uploaded icon", "id", newID, "error", err)
		}
	}

	return newID, nil
}

// UploadIconAsset takes any actions.Icon, retrieves its bytes (using the cache if possible),
// and uploads it to Yoto if it is not already a Yoto icon, returning the Yoto icon reference (e.g. "yoto:#<mediaId>").
func UploadIconAsset(client *yoto.Client, icon Icon, cache *IconCache) (string, error) {
	if icon.Provider() == "yoto" {
		id := icon.ID()
		return resolveIcon(id), nil
	}

	var data []byte
	var err error
	if cache != nil {
		data, err = cache.Get(icon)
	} else {
		data, err = icon.Bytes()
	}
	if err != nil {
		return "", fmt.Errorf("failed to get icon bytes: %w", err)
	}

	yotoID, err := UploadIconBytes(client, data)
	if err != nil {
		return "", fmt.Errorf("failed to upload icon to Yoto: %w", err)
	}

	return resolveIcon(yotoID), nil
}

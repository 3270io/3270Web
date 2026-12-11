// SPDX-License-Identifier: AGPL-3.0-or-later

package assets

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

//go:generate go-bindata -pkg assets -o bindata.go -mode 493 -prefix ../../s3270-bin ../../s3270-bin/...

// ExtractS3270 writes the embedded s3270 binary for the current platform to a temp location.
func ExtractS3270() (string, error) {
	assetName, err := findEmbeddedS3270AssetName(runtime.GOOS, runtime.GOARCH, AssetNames())
	if err != nil {
		return "", err
	}
	return extract(assetName)
}

// ExtractPr3287 writes the embedded pr3287 to a temp location. Only Windows
// has one; elsewhere it comes from the system's own packages.
func ExtractPr3287() (string, error) {
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("no embedded pr3287 for %s", runtime.GOOS)
	}
	return extract("pr3287.exe")
}

func extract(assetName string) (string, error) {
	data, err := Asset(assetName)
	if err != nil {
		return "", fmt.Errorf("embedded binary %q could not be loaded: %w", assetName, err)
	}

	// Named for its contents: a new version must not be taken for the old one,
	// and may not be able to overwrite it while another copy of 3270Web is
	// running it.
	sum := sha256.Sum256(data)
	cacheDir := filepath.Join(os.TempDir(), "3270Web", fmt.Sprintf("%x", sum[:6]))
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}

	outPath := filepath.Join(cacheDir, assetName)
	if existing, err := os.ReadFile(outPath); err == nil && bytes.Equal(existing, data) {
		return outPath, nil
	}

	if err := os.WriteFile(outPath, data, 0o755); err != nil {
		return "", err
	}

	return outPath, nil
}

func findEmbeddedS3270AssetName(goos, goarch string, available []string) (string, error) {
	assets := make(map[string]struct{}, len(available))
	for _, name := range available {
		assets[name] = struct{}{}
	}
	for _, candidate := range embeddedS3270AssetCandidates(goos, goarch) {
		if _, ok := assets[candidate]; ok {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("embedded s3270 binary not found for %s/%s", goos, goarch)
}

func embeddedS3270AssetCandidates(goos, goarch string) []string {
	switch goos {
	case "windows":
		return []string{
			"s3270-windows-" + goarch + ".exe",
			"s3270-windows.exe",
			"s3270.exe",
		}
	default:
		return []string{
			"s3270-" + goos + "-" + goarch,
			"s3270-" + goos,
			"s3270",
		}
	}
}

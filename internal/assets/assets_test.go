// SPDX-License-Identifier: AGPL-3.0-or-later

package assets

import (
	"bytes"
	"os"
	"testing"
)

func TestFindEmbeddedS3270AssetName_WindowsFallback(t *testing.T) {
	name, err := findEmbeddedS3270AssetName("windows", "amd64", []string{"s3270.exe"})
	if err != nil {
		t.Fatalf("findEmbeddedS3270AssetName returned error: %v", err)
	}
	if name != "s3270.exe" {
		t.Fatalf("name = %q, want %q", name, "s3270.exe")
	}
}

func TestFindEmbeddedS3270AssetName_LinuxPlatformSpecific(t *testing.T) {
	name, err := findEmbeddedS3270AssetName("linux", "amd64", []string{"s3270-linux-amd64", "s3270.exe"})
	if err != nil {
		t.Fatalf("findEmbeddedS3270AssetName returned error: %v", err)
	}
	if name != "s3270-linux-amd64" {
		t.Fatalf("name = %q, want %q", name, "s3270-linux-amd64")
	}
}

// A new version can be the same size as the old one, and an upgrade that kept
// the old file would look like it had worked.
func TestExtractReplacesADifferentFileOfTheSameSize(t *testing.T) {
	path, err := extract("s3270.exe")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A scratch temp directory, so a copy in use is left alone.
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TMPDIR", os.Getenv("TMP"))
	if path, err = extract("s3270.exe"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, len(want)), 0o755); err != nil {
		t.Fatal(err)
	}
	if path, err = extract("s3270.exe"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
		t.Error("a file that is not the embedded one was kept because it is the same size")
	}
}

func TestFindEmbeddedS3270AssetName_NoPlatformMatch(t *testing.T) {
	_, err := findEmbeddedS3270AssetName("linux", "amd64", []string{"s3270.exe"})
	if err == nil {
		t.Fatal("expected error when no linux embedded binary is available")
	}
}

package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFFmpegTrustedSources(t *testing.T) {
	if _, e := hex.DecodeString(ffmpegArchiveSHA); e != nil || len(ffmpegArchiveSHA) != 64 {
		t.Fatal("invalid pinned SHA")
	}
	for _, u := range []string{ffmpegArchiveURL, "https://release-assets.githubusercontent.com/x", "https://objects.githubusercontent.com/x"} {
		r, e := http.NewRequest("GET", u, nil)
		if e != nil || !allowedFFmpegDownload(r) {
			t.Fatal("trusted source rejected")
		}
	}
	for _, u := range []string{"http://github.com/x", "https://github.com.evil.invalid/x", "https://github.com:444/x", "https://user@github.com/x", "https://evil.invalid/x"} {
		r, e := http.NewRequest("GET", u, nil)
		if e != nil || allowedFFmpegDownload(r) {
			t.Fatal("untrusted source accepted")
		}
	}
}
func TestFFmpegArchiveExtraction(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.zip")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	w := zip.NewWriter(f)
	for _, entry := range []struct{ name, data string }{{"safe/bin/ffmpeg.exe", "test not executable"}, {"../evil", "private test"}, {"safe/LICENSE", "license fixture"}, {"duplicate", "a"}, {"duplicate", "b"}} {
		x, e := w.Create(entry.name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = x.Write([]byte(entry.data)); e != nil {
			t.Fatal(e)
		}
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	f.Close()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256(b)
	digest := hex.EncodeToString(hash[:])
	// Any altered expected digest must be rejected before extraction.
	if f, _, e := verifiedFFmpegZip(path, strings.Repeat("0", 64)); e == nil {
		f.Close()
		t.Fatal("wrong archive accepted")
	}
	f, z, e := verifiedFFmpegZip(path, digest)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	dest := filepath.Join(dir, "encoder.exe")
	if e = extractFFmpegMember(z, "safe/bin/ffmpeg.exe", dest, 64); e != nil {
		t.Fatal(e)
	}
	if b, e = os.ReadFile(dest); e != nil || string(b) != "test not executable" {
		t.Fatal("wrong extraction result")
	}
	if e = checkFFmpegPE(dest); e == nil {
		t.Fatal("non-PE accepted")
	}
	if e = extractFFmpegMember(z, "duplicate", filepath.Join(dir, "duplicate"), 64); e == nil {
		t.Fatal("duplicate accepted")
	}
	if e = extractFFmpegMember(z, "safe/LICENSE", filepath.Join(dir, "oversize"), 2); e == nil {
		t.Fatal("oversize accepted")
	}
	if _, e = os.Stat(filepath.Join(dir, "..", "evil")); !os.IsNotExist(e) {
		t.Fatal("unexpected traversal output")
	}
}

// Optional audit of the real upstream ZIP, explicitly provided by the operator.
// This checks extraction/repair of the verified local cache without ever executing a binary.
func TestOfficialFFmpegArchiveCacheRepair(t *testing.T) {
	archive := os.Getenv("QUICKSNAP_TEST_FFMPEG_ARCHIVE_CHECK")
	if archive == "" {
		t.Skip("official archive audit path not supplied")
	}
	root := t.TempDir()
	dir := ffmpegComponentDir(root)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	exe, cleanup, e := prepareVerifiedFFmpegFile(archive, dir, ffmpegArchiveSHA)
	if e != nil {
		t.Fatal(e)
	}
	if e = commitVerifiedFFmpeg(root, exe); e != nil {
		cleanup()
		t.Fatal(e)
	}
	cleanup()
	cached, _, e := prepareManagedFFmpeg(root, nil)
	if e != nil || cached != ffmpegCachedExe(root) {
		t.Fatalf("valid cache failed: %v", e)
	}
	if e = os.WriteFile(cached, []byte("modified"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = prepareManagedFFmpeg(root, nil); e == nil {
		t.Fatal("modified executable accepted")
	}
	exe, cleanup, e = prepareVerifiedFFmpegFile(archive, dir, ffmpegArchiveSHA)
	if e != nil {
		t.Fatal(e)
	}
	defer cleanup()
	if e = commitVerifiedFFmpeg(root, exe); e != nil {
		t.Fatal(e)
	}
	if _, _, e = prepareManagedFFmpeg(root, nil); e != nil {
		t.Fatalf("reinstall did not repair executable: %v", e)
	}
	t.Log("official ZIP, x64 PE, GPLv3 LICENSE, cached executable tamper rejection and verified repair passed; no binary executed")
}

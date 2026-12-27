package main

import (
	"strings"
	"testing"
)

func TestGitHubRepoSource(t *testing.T) {
	for _, s := range []string{"https://github.com/example-org/example-repo", "https://github.com/example-org/example-repo.git"} {
		if r, ok := githubRepo(s); !ok || r != "example-org/example-repo" {
			t.Fatalf("repo %q: %q %v", s, r, ok)
		}
	}
	for _, s := range []string{"http://github.com/a/b", "https://github.com.evil.com/a/b", "https://github.com@evil.com/a/b", "https://github.com/a/b/releases", "https://github.com/a/../b", "https://github.com/a/b?token=abc", "https://github.com:123/a/b"} {
		if _, ok := githubRepo(s); ok {
			t.Fatalf("accepted %s", s)
		}
	}
}
func TestChecksumValidation(t *testing.T) {
	h := strings.Repeat("ab", 32)
	f := "QuickSnap-v1.0.1-Windows-x64.zip"
	if got, e := parseChecksum(h+"  "+f+"\r\n", f); e != nil || got != h {
		t.Fatal(got, e)
	}
	for _, s := range []string{h + "  unrelated.zip", "abc *" + f, h + "  " + f + "\n" + strings.Repeat("ef", 32) + "  " + f} {
		if _, e := parseChecksum(s, f); e == nil {
			t.Fatal("invalid accepted")
		}
	}
}

func TestPreferSetupAndKeepZIPFallback(t *testing.T) {
	tag := "v1.0.4"
	setup, zip := releaseAssetNames(tag)
	assets := []releaseAsset{{ID: 1, Name: zip}, {ID: 2, Name: "SHA256SUMS.txt"}, {ID: 3, Name: "untrusted.exe"}}
	got, sha := chooseReleaseAsset(tag, assets)
	if got.Name != zip || sha.ID != 2 {
		t.Fatal("ZIP fallback unavailable")
	}
	assets = append(assets, releaseAsset{ID: 4, Name: setup})
	got, sha = chooseReleaseAsset(tag, assets)
	if got.Name != setup || got.ID != 4 || sha.ID != 2 {
		t.Fatal("Setup not preferred")
	}
	h := strings.Repeat("ef", 32)
	manifest := h + "  " + zip + "\n" + h + "  " + setup + "\n"
	if sum, e := parseChecksum(manifest, got.Name); e != nil || sum != h {
		t.Fatal("Setup checksum missing", e)
	}
	got, _ = chooseReleaseAsset(tag, []releaseAsset{{ID: 7, Name: "../" + setup}})
	if got.ID != 0 {
		t.Fatal("unexpected filename selected")
	}
}

func TestPublicReleaseAssetURL(t *testing.T) {
	got := publicAssetURL("AgentCode996/quicksnap", "v1.0.1", "QuickSnap-v1.0.1-Windows-x64.zip")
	if got != "https://github.com/AgentCode996/quicksnap/releases/download/v1.0.1/QuickSnap-v1.0.1-Windows-x64.zip" {
		t.Fatal(got)
	}
}

func TestFormerPublicRepoMigration(t *testing.T) {
	for _, old := range []string{"https://github.com/AgentCode996/quicksnap-public", "https://github.com/agentcode996/QUICKSNAP-PUBLIC.git/", " https://github.com/AgentCode996/quicksnap-public "} {
		if got := migrateUpdateSource(old); got != defaultUpdateSource {
			t.Fatalf("migration: %q", got)
		}
	}
	for _, unchanged := range []string{"", "https://github.com/AgentCode996/quicksnap", "https://github.com/another/quicksnap-public", "https://example.com/quicksnap-public", "https://github.com/AgentCode996/quicksnap-public?custom=1"} {
		if got := migrateUpdateSource(unchanged); got != unchanged {
			t.Fatalf("unexpected change: %q", got)
		}
	}
}

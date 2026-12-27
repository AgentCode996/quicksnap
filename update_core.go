package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const defaultUpdateSource = "https://github.com/AgentCode996/quicksnap"

var githubPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func githubRepo(source string) (string, bool) {
	u, e := url.Parse(source)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "." || parts[0] == ".." || parts[1] == "." || parts[1] == ".." || !githubPart.MatchString(parts[0]) || !githubPart.MatchString(parts[1]) {
		return "", false
	}
	return parts[0] + "/" + strings.TrimSuffix(parts[1], ".git"), true
}

// Migrate only the former public repository alias, not user-defined update
// sources or an explicitly empty source (updates disabled).
func migrateUpdateSource(source string) string {
	repo, ok := githubRepo(strings.TrimSpace(source))
	if ok && strings.EqualFold(repo, "AgentCode996/quicksnap-public") {
		return defaultUpdateSource
	}
	return source
}
func parseChecksum(raw, filename string) (string, error) {
	var result string
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) != 2 || strings.TrimPrefix(parts[1], "*") != filename {
			continue
		}
		b, e := hex.DecodeString(parts[0])
		if e != nil || len(b) != 32 {
			return "", fmt.Errorf("SHA256 格式无效")
		}
		if result != "" && !strings.EqualFold(result, parts[0]) {
			return "", fmt.Errorf("SHA256 清单冲突")
		}
		result = strings.ToLower(parts[0])
	}
	if result == "" || sc.Err() != nil {
		return "", fmt.Errorf("找不到安装包的 SHA256")
	}
	return result, nil
}

// GitHub release assets are selected by exact deterministic names. Prefer the
// user-friendly setup installer, retaining ZIP support for older releases.
type releaseAsset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

func releaseAssetNames(tag string) (setup, zip string) {
	return "QuickSnap-" + tag + "-Windows-x64-Setup.exe", "QuickSnap-" + tag + "-Windows-x64.zip"
}
func chooseReleaseAsset(tag string, assets []releaseAsset) (pack, checksum releaseAsset) {
	setupName, zipName := releaseAssetNames(tag)
	var setup, zip releaseAsset
	for _, a := range assets {
		if a.ID <= 0 {
			continue
		}
		switch a.Name {
		case setupName:
			setup = a
		case zipName:
			zip = a
		case "SHA256SUMS.txt":
			checksum = a
		}
	}
	if setup.ID > 0 {
		return setup, checksum
	}
	return zip, checksum
}

// A public update never accesses Git Credential Manager or sends credentials.
// Assets have deterministic names and are downloaded from public GitHub URLs.
func publicAssetURL(repo, tag, filename string) string {
	return "https://github.com/" + repo + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape(filename)
}

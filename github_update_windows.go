package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func githubRequest(path, accept string) (*http.Response, error) {
	req, e := http.NewRequest("GET", "https://api.github.com"+path, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "QuickSnap/"+Version)
	c := secureClient()
	return c.Do(req)
}

type ghRelease struct {
	Tag        string         `json:"tag_name"`
	Body       string         `json:"body"`
	Assets     []releaseAsset `json:"assets"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
}

func readGitHubRelease(repo string) (*releaseManifest, string, error) {
	resp, e := githubRequest("/repos/"+repo+"/releases/latest", "application/vnd.github+json")
	if e != nil {
		return nil, "", fmt.Errorf("GitHub 更新检查失败，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("GitHub 返回 %d：公开发行尚未发布、链接无效或匿名访问暂受限制。", resp.StatusCode)
	}
	var release ghRelease
	if e = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&release); e != nil {
		return nil, "", fmt.Errorf("无法解析正式发行版本")
	}
	if release.Draft || release.Prerelease || !isNewer(release.Tag) {
		return nil, "没有检测到新版本", nil
	}
	pack, checksum := chooseReleaseAsset(release.Tag, release.Assets)
	want := pack.Name
	if pack.ID <= 0 || checksum.ID <= 0 {
		return nil, "", fmt.Errorf("发行页尚未包含完整安装包及 SHA256 校验文件")
	}
	res, e := secureClient().Get(publicAssetURL(repo, release.Tag, checksum.Name))
	if e != nil {
		return nil, "", fmt.Errorf("无法读取 SHA256 校验文件")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, "", fmt.Errorf("读取校验文件失败，HTTP %d", res.StatusCode)
	}
	content, e := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if e != nil {
		return nil, "", fmt.Errorf("读取校验文件失败")
	}
	digest, e := parseChecksum(string(content), want)
	if e != nil {
		return nil, "", e
	}
	if pack.Digest != "" && !strings.EqualFold(pack.Digest, "sha256:"+digest) {
		return nil, "", fmt.Errorf("GitHub 发行文件摘要与校验文件不一致")
	}
	if len(release.Body) > 6000 {
		release.Body = release.Body[:6000]
	}
	return &releaseManifest{Version: release.Tag, Notes: release.Body, SHA256: digest, GitHubRepo: repo, AssetID: pack.ID, FileName: pack.Name, URL: publicAssetURL(repo, release.Tag, pack.Name)}, "发现新版 " + release.Tag, nil
}
func downloadGitHubAsset(r releaseManifest) (*http.Response, error) {
	return secureClient().Get(publicAssetURL(r.GitHubRepo, r.Version, r.FileName))
}

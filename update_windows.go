package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var updateWindow, sourceEdit uintptr
var updateClass = "QuickSnap.Update"
var updateProc = syscall.NewCallback(updateWndProc)
var updateResult string
var pending *releaseManifest

type releaseManifest struct {
	Version    string `json:"version"`
	Notes      string `json:"notes"`
	URL        string `json:"url"`
	SHA256     string `json:"sha256"`
	GitHubRepo string `json:"-"`
	AssetID    int64  `json:"-"`
	FileName   string `json:"-"`
}

func validHTTPS(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func isNewer(ver string) bool {
	a, b := strings.Split(strings.TrimPrefix(ver, "v"), "."), strings.Split(Version, ".")
	if len(a) != 3 {
		return false
	}
	aa := [3]int{}
	bb := [3]int{}
	for j := 0; j < 3; j++ {
		v, e := strconv.Atoi(a[j])
		if e != nil || v < 0 {
			return false
		}
		aa[j] = v
		bb[j], _ = strconv.Atoi(b[j])
	}
	for j := range aa {
		if aa[j] != bb[j] {
			return aa[j] > bb[j]
		}
	}
	return false
}
func secureClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || !validHTTPS(req.URL.String()) {
			return fmt.Errorf("不安全的跳转")
		}
		if !strings.EqualFold(req.URL.Host, "api.github.com") {
			req.Header.Del("Authorization")
		}
		return nil
	}}
}
func editStr(h uintptr) string {
	n := call(u, "GetWindowTextLengthW", h)
	b := make([]uint16, n+1)
	call(u, "GetWindowTextW", h, pin(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func openUpdate() {
	if updateWindow != 0 {
		call(u, "SetForegroundWindow", updateWindow)
		return
	}
	updateWindow = window(updateClass, "QuickSnap · 版本与更新", 0x00CA0000, 0, 145, 140, 620, 305)
	makeControl := func(cls, s string, style uintptr, x, y, width, height, id int) uintptr {
		h := call(u, "CreateWindowExW", 0, w(cls), w(s), 0x50000000|style, i(x), i(y), i(width), i(height), updateWindow, i(id), instance, 0)
		call(u, "SendMessageW", h, 0x30, hfont, 1)
		return h
	}
	makeControl("STATIC", "当前版本 v"+Version+" · 公开非商业版", 0, 20, 20, 565, 28, 0)
	makeControl("STATIC", "GitHub 仓库或 HTTPS 更新清单（留空停用）", 0, 20, 60, 565, 28, 0)
	sourceEdit = makeControl("EDIT", updateSource, 0x00800080, 20, 92, 565, 32, 101)
	makeControl("BUTTON", "保存来源", 0, 20, 150, 170, 40, 102)
	makeControl("BUTTON", "检查更新", 0, 205, 150, 170, 40, 103)
	makeControl("BUTTON", "历史 / 说明", 0, 390, 150, 195, 40, 104)
	makeControl("STATIC", "公开 GitHub 匿名检查，无需 GitHub 登录。", 0, 20, 212, 565, 28, 0)
	call(u, "ShowWindow", updateWindow, 5)
}
func updateWndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x0111:
		switch wp & 0xffff {
		case 102, 103:
			s := strings.TrimSpace(editStr(sourceEdit))
			if s != "" && !validHTTPS(s) {
				msg("仅接受 HTTPS 更新清单地址")
				return 0
			}
			s = migrateUpdateSource(s)
			updateSource = s
			saveConfig()
			if wp&0xffff == 102 {
				msg("更新来源已保存")
				return 0
			}
			if s == "" {
				msg("尚未配置发布服务器。")
				return 0
			}
			if busy {
				return 0
			}
			busy = true
			state("检查更新中…")
			go func() {
				defer call(u, "PostMessageW", hwnd, 0x8002, 0, 0)
				pending = nil
				updateResult = ""
				if repo, ok := githubRepo(s); ok {
					var e error
					pending, updateResult, e = readGitHubRelease(repo)
					if e != nil {
						updateResult = e.Error()
					}
					return
				}
				resp, e := secureClient().Get(s)
				if e != nil {
					updateResult = e.Error()
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != 200 {
					updateResult = resp.Status
					return
				}
				var r releaseManifest
				if e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); e != nil {
					updateResult = e.Error()
					return
				}
				if !isNewer(r.Version) {
					updateResult = "没有检测到新版本"
					return
				}
				hash, e := hex.DecodeString(r.SHA256)
				if !validHTTPS(r.URL) || e != nil || len(hash) != 32 {
					updateResult = "更新清单无效"
					return
				}
				pending = &r
				updateResult = "发现新版 " + r.Version
			}()
		case 104:
			msg("公开版 v1.0.2：修复安装器版本资源尾部填充误判。\n v1.0.1：修复中文安装器及安全语言回退。\n v1.0.0：截图、标注、防白闪、图标工具栏、压缩、GIF、可选外部 OCR、公开匿名更新。\n许可证：PolyForm Noncommercial 1.0.0；商业使用另行授权。")
		}
		return 0
	case 0x0010:
		call(u, "DestroyWindow", h)
		updateWindow = 0
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), wp, lp)
}
func initUpdateClass() {
	p, _ := syscall.UTF16PtrFromString(updateClass)
	cl := wc{Style: 3, Proc: updateProc, Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Brush: 6, Class: p}
	cl.Size = uint32(unsafe.Sizeof(cl))
	call(u, "RegisterClassExW", ptr(&cl))
}
func showUpdateResult() {
	busy = false
	state(updateResult)
	if pending == nil {
		msg(updateResult)
		return
	}
	r := *pending
	if !confirm(updateResult + "\n\n" + r.Notes + "\n\n是否下载并核对更新包？") {
		return
	}
	busy = true
	state("下载并核对更新包…")
	go func() {
		defer call(u, "PostMessageW", hwnd, 0x8003, 0, 0)
		var resp *http.Response
		var e error
		if r.GitHubRepo != "" {
			resp, e = downloadGitHubAsset(r)
		} else {
			resp, e = secureClient().Get(r.URL)
		}
		if e != nil {
			updateResult = e.Error()
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			updateResult = resp.Status
			return
		}
		dir := filepath.Join(cfgDir, "updates")
		os.MkdirAll(dir, 0700)
		f, e := os.CreateTemp(dir, "*.part")
		if e != nil {
			updateResult = e.Error()
			return
		}
		defer os.Remove(f.Name())
		hash := sha256.New()
		n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, 250<<20))
		closeE := f.Close()
		if e != nil || closeE != nil || n >= 250<<20 || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), r.SHA256) {
			updateResult = "更新包不完整或 SHA256 不匹配，已丢弃"
			return
		}
		name := "QuickSnap-" + strings.TrimPrefix(r.Version, "v") + ".zip"
		if r.GitHubRepo != "" && r.FileName != "" {
			name = filepath.Base(r.FileName)
		}
		dest := filepath.Join(dir, name)
		os.Remove(dest)
		if e = os.Rename(f.Name(), dest); e != nil {
			updateResult = e.Error()
			return
		}
		if strings.HasSuffix(strings.ToLower(name), "-setup.exe") {
			updateResult = "已验证安装程序：" + dest + "\n请退出 QuickSnap，通过资源管理器双击安装程序完成升级。程序不会自动执行。"
		} else {
			updateResult = "已验证更新包：" + dest + "\n请退出 QuickSnap，解压新版，再运行安装脚本。"
		}
	}()
}

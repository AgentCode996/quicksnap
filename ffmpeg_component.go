package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"debug/pe"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const ffmpegVersion = "9.1"
const ffmpegArchiveName = "ffmpeg-9.1-essentials_build.zip"
const ffmpegArchiveURL = "https://github.com/GyanD/codexffmpeg/releases/download/9.1/" + ffmpegArchiveName
const ffmpegArchiveSHA = "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd"
const ffmpegArchiveLimit = int64(160 << 20)
const ffmpegExeLimit = int64(250 << 20)
const ffmpegExeSHA = "ed8f66cb877087a96f5bbb40a2944f0e764f2ad8870d5cb647360d912e62bc07"
const ffmpegExeSize = int64(110590976)
const ffmpegLicenseSHA = "8ceb4b9ee5adedde47b31e975c1d90c73ad27b6b165a1dcd80c7c545eb65b903"
const ffmpegLicenseSize = int64(35147)
const ffprobeExeSHA = "df0199f606faa88e9ad192732a7c3987acfb647663534c297772e17730611a08"
const ffprobeExeSize = int64(110374912)

func ffmpegComponentDir(root string) string {
	return filepath.Join(root, "components", "ffmpeg-"+ffmpegVersion)
}
func ffmpegComponentArchive(root string) string {
	return filepath.Join(ffmpegComponentDir(root), ffmpegArchiveName)
}
func ffmpegCachedExe(root string) string {
	return filepath.Join(ffmpegComponentDir(root), "verified", "ffmpeg.exe")
}
func ffmpegArchiveExists(root string) bool {
	for _, p := range []string{ffmpegCachedExe(root), ffmpegComponentArchive(root)} {
		f, e := os.Lstat(p)
		if e == nil && f.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func ffmpegHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	tr.ResponseHeaderTimeout = 45 * time.Second
	return &http.Client{Transport: tr, Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !allowedFFmpegDownload(req) || len(via) >= 5 {
			return fmt.Errorf("FFmpeg 下载跳转被拒绝")
		}
		return nil
	}}
}
func allowedFFmpegDownload(req *http.Request) bool {
	if req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Port() != "" && req.URL.Port() != "443") {
		return false
	}
	switch strings.ToLower(req.URL.Hostname()) {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

type ffmpegProgressWriter struct {
	to             io.Writer
	total, current int64
	last           time.Time
	progress       func(string)
}

func (w *ffmpegProgressWriter) Write(p []byte) (int, error) {
	n, e := w.to.Write(p)
	w.current += int64(n)
	if w.progress != nil && time.Since(w.last) > time.Second {
		w.last = time.Now()
		if w.total > 0 {
			w.progress(fmt.Sprintf("下载 MP4 组件 · %d%%", w.current*100/w.total))
		} else {
			w.progress(fmt.Sprintf("下载 MP4 组件 · %.0f MB", float64(w.current)/(1<<20)))
		}
	}
	return n, e
}

func installFFmpegComponent(parent context.Context, root string, progress func(string)) error {
	dir := ffmpegComponentDir(root)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, ffmpegArchiveURL, nil)
	if e != nil {
		return e
	}
	if !allowedFFmpegDownload(req) {
		return fmt.Errorf("FFmpeg 来源无效")
	}
	if progress != nil {
		progress("正在连接官方链接的 FFmpeg 发布源…")
	}
	resp, e := ffmpegHTTPClient().Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("FFmpeg 下载失败：HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > ffmpegArchiveLimit {
		return fmt.Errorf("FFmpeg 安装包超过大小限制")
	}
	tmp, e := os.CreateTemp(dir, "download-*.part")
	if e != nil {
		return e
	}
	temp := tmp.Name()
	defer os.Remove(temp)
	h := sha256.New()
	w := &ffmpegProgressWriter{to: io.MultiWriter(tmp, h), total: resp.ContentLength, progress: progress}
	n, e := io.Copy(w, io.LimitReader(resp.Body, ffmpegArchiveLimit+1))
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if n == 0 || n > ffmpegArchiveLimit || (resp.ContentLength >= 0 && n != resp.ContentLength) {
		return fmt.Errorf("FFmpeg 安装包下载不完整或超过限制")
	}
	if progress != nil {
		progress("正在校验 MP4 组件 SHA256…")
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), ffmpegArchiveSHA) {
		return fmt.Errorf("FFmpeg 安装包 SHA256 不符，已拒绝安装")
	}
	// Verify ZIP member layout and PE before committing the cached archive.
	if progress != nil {
		progress("正在验证 ZIP 内容和 x64 编码程序…")
	}
	exe, cleanup, e := prepareVerifiedFFmpegFile(temp, dir, ffmpegArchiveSHA)
	if e != nil {
		return e
	}
	defer cleanup()
	if exe == "" {
		return fmt.Errorf("FFmpeg 组件校验失败")
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = os.Rename(temp, ffmpegComponentArchive(root)); e != nil {
		return e
	}
	return commitVerifiedFFmpeg(root, exe)
}

func verifiedFFmpegZip(path, expected string) (*os.File, *zip.Reader, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, nil, e
	}
	fail := func(err error) (*os.File, *zip.Reader, error) { f.Close(); return nil, nil, err }
	info, e := f.Stat()
	if e != nil {
		return fail(e)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > ffmpegArchiveLimit {
		return fail(fmt.Errorf("FFmpeg ZIP 大小或类型无效"))
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return fail(e)
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expected) {
		return fail(fmt.Errorf("MP4 组件完整性校验失败，请在设置中重新安装"))
	}
	z, e := zip.NewReader(f, info.Size())
	if e != nil {
		return fail(e)
	}
	return f, z, nil
}

// Exact member names only; no ZIP-provided paths are used as filesystem destinations.
func extractFFmpegMember(z *zip.Reader, name, dest string, max int64) error {
	var found *zip.File
	for _, item := range z.File {
		if item.Name == name {
			if found != nil {
				return fmt.Errorf("FFmpeg ZIP 存在重复成员")
			}
			found = item
		}
	}
	if found == nil {
		return fmt.Errorf("FFmpeg ZIP 缺少必要成员：%s", filepath.Base(name))
	}
	if !found.Mode().IsRegular() || found.UncompressedSize64 == 0 || found.UncompressedSize64 > uint64(max) {
		return fmt.Errorf("FFmpeg ZIP 成员类型或大小无效")
	}
	r, e := found.Open()
	if e != nil {
		return e
	}
	defer r.Close()
	f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	n, e := io.Copy(f, io.LimitReader(r, max+1))
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil || n != int64(found.UncompressedSize64) || n > max {
		os.Remove(dest)
		if e != nil {
			return e
		}
		return fmt.Errorf("FFmpeg ZIP 成员不完整")
	}
	return nil
}
func checkFFmpegPE(path string) error {
	f, e := pe.Open(path)
	if e != nil {
		return fmt.Errorf("FFmpeg PE 文件解析失败：%w", e)
	}
	defer f.Close()
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("FFmpeg 不是 Windows x64 程序")
	}
	if _, ok := f.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return fmt.Errorf("FFmpeg PE 不是 64 位可执行程序")
	}
	return nil
}
func prepareVerifiedFFmpegFile(archive, dir, expected string) (string, func(), error) {
	f, z, e := verifiedFFmpegZip(archive, expected)
	if e != nil {
		return "", func() {}, e
	}
	defer f.Close()
	run, e := os.MkdirTemp(dir, "encoder-")
	if e != nil {
		return "", func() {}, e
	}
	cleanup := func() { os.RemoveAll(run) }
	exe := filepath.Join(run, "ffmpeg.exe")
	prefix := "ffmpeg-" + ffmpegVersion + "-essentials_build/"
	if e = extractFFmpegMember(z, prefix+"bin/ffmpeg.exe", exe, ffmpegExeLimit); e != nil {
		cleanup()
		return "", func() {}, e
	}
	if e = extractFFmpegMember(z, prefix+"LICENSE", filepath.Join(run, "LICENSE"), 4<<20); e != nil {
		cleanup()
		return "", func() {}, e
	}
	if e = verifyComponentFile(exe, ffmpegExeSHA, ffmpegExeSize); e != nil {
		cleanup()
		return "", func() {}, e
	}
	if e = verifyComponentFile(filepath.Join(run, "LICENSE"), ffmpegLicenseSHA, ffmpegLicenseSize); e != nil {
		cleanup()
		return "", func() {}, e
	}
	if e = checkFFmpegPE(exe); e != nil {
		cleanup()
		return "", func() {}, e
	}
	return exe, cleanup, nil
}
func verifyComponentFile(path, digest string, size int64) error {
	fi, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !fi.Mode().IsRegular() || fi.Size() != size {
		return fmt.Errorf("MP4 组件类型或大小校验失败")
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, size+1))
	if e != nil {
		return e
	}
	if n != size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), digest) {
		return fmt.Errorf("MP4 组件文件 SHA256 校验失败，请重新安装")
	}
	return nil
}
func commitVerifiedFFmpeg(root, exe string) error {
	dir := filepath.Dir(ffmpegCachedExe(root))
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	// Only the two known members are replaced. Refuse an unexpected DLL or file
	// in the executable directory instead of running from it.
	entries, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	for _, item := range entries {
		if item.Name() != "ffmpeg.exe" && item.Name() != "LICENSE" {
			return fmt.Errorf("MP4 组件目录含未知文件，请保留并检查后重装")
		}
	}
	for _, member := range []string{"ffmpeg.exe", "LICENSE"} {
		if e = os.Rename(filepath.Join(filepath.Dir(exe), member), filepath.Join(dir, member)); e != nil {
			return e
		}
	}
	return nil
}
func prepareManagedFFmpeg(root string, progress func(string)) (string, func(), error) {
	noop := func() {}
	exe := ffmpegCachedExe(root)
	dir := filepath.Dir(exe)
	if _, e := os.Lstat(exe); os.IsNotExist(e) {
		if progress != nil {
			progress("正在首次校验并释放 MP4 组件…")
		}
		temp, cleanup, e := prepareVerifiedFFmpegFile(ffmpegComponentArchive(root), ffmpegComponentDir(root), ffmpegArchiveSHA)
		if e != nil {
			return "", noop, e
		}
		defer cleanup()
		if e = commitVerifiedFFmpeg(root, temp); e != nil {
			return "", noop, e
		}
	}
	if progress != nil {
		progress("正在校验本机 MP4 编码程序…")
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return "", noop, e
	}
	for _, item := range entries {
		if item.Name() != "ffmpeg.exe" && item.Name() != "LICENSE" {
			return "", noop, fmt.Errorf("MP4 组件目录含未知文件，已拒绝执行")
		}
	}
	if e = verifyComponentFile(exe, ffmpegExeSHA, ffmpegExeSize); e != nil {
		return "", noop, e
	}
	if e = verifyComponentFile(filepath.Join(dir, "LICENSE"), ffmpegLicenseSHA, ffmpegLicenseSize); e != nil {
		return "", noop, e
	}
	if e = checkFFmpegPE(exe); e != nil {
		return "", noop, e
	}
	return exe, noop, nil
}

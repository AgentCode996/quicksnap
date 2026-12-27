package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const ffmpegProgressMessage = 0x8013
const ffmpegInstallDoneMessage = 0x8014
const ffmpegInstallPhaseDone = 0x8015

var ffmpegProgress = make(chan string, 1)
var ffmpegInstallResult = make(chan error, 1)
var ffmpegCancel context.CancelFunc

func reportFFmpegProgress(s string) {
	select {
	case <-ffmpegProgress:
	default:
	}
	select {
	case ffmpegProgress <- s:
	default:
	}
	call(u, "PostMessageW", hwnd, ffmpegProgressMessage, 0, 0)
}
func showFFmpegProgress() {
	select {
	case s := <-ffmpegProgress:
		state(s)
	default:
	}
}
func componentButtonLabel() string {
	if ffmpegCancel != nil {
		return "取消 MP4 下载"
	}
	return "MP4 编码组件"
}
func confirmFFmpegInstall() bool {
	return confirm("MP4 需要可选的本机 FFmpeg 9.1 编码组件。\n来源：FFmpeg 官网列出的 gyan.dev Windows x64 Essentials（GPLv3），通过其固定 GitHub 发行包下载，约 114 MB。\n下载后校验固定 SHA256 和 Windows x64 可执行格式；仅在当前用户 QuickSnap 组件目录使用，不改系统 PATH、不需要管理员权限、不上传录制画面。建议预留 512 MB 磁盘。\n是否下载并启用？")
}
func verifyManagedEncoder(parent context.Context, exe string) error {
	// The caller has verified the pinned archive and extracted a fresh executable.
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-hide_banner", "-encoders")
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("FFmpeg 不能在此 Windows/CPU 上启动：%w", e)
	}
	if !bytes.Contains(output, []byte("libx264 ")) {
		return fmt.Errorf("当前 FFmpeg 不支持 H.264 (libx264) 编码")
	}
	return nil
}
func startFFmpegInstallContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	ffmpegCancel = cancel
	restoreMain()
	invalidate(hwnd)
	return ctx
}
func clearFFmpegInstallContext() {
	if ffmpegCancel != nil {
		ffmpegCancel()
		ffmpegCancel = nil
		invalidate(hwnd)
	}
}
func configureMP4Component() {
	if ffmpegCancel != nil {
		ffmpegCancel()
		state("正在取消 MP4 组件下载…")
		return
	}
	if busy || recording || overlay != 0 || editor != 0 || pickerHandle != 0 || recordingSettingsHandle != 0 {
		return
	}
	if ffmpegArchiveExists(cfgDir) && !confirm("已发现本机 MP4 编码组件缓存。每次使用均重新核对编码程序固定 SHA256。\n是否重新下载该组件（约 114 MB）？选“否”将保留现有组件。") {
		return
	}
	if !confirmFFmpegInstall() {
		return
	}
	if !recordingSpace(cfgDir) {
		msg("剩余磁盘空间不足 512 MB，未下载组件。")
		return
	}
	busy = true
	ctx := startFFmpegInstallContext()
	state("正在准备 MP4 组件…")
	go func() {
		e := installFFmpegComponent(ctx, cfgDir, reportFFmpegProgress)
		if e == nil {
			exe, cleanup, err := prepareManagedFFmpeg(cfgDir, reportFFmpegProgress)
			if err == nil {
				err = verifyManagedEncoder(ctx, exe)
			}
			cleanup()
			e = err
			if e == nil {
				e = ctx.Err()
			}
		}
		ffmpegInstallResult <- e
		call(u, "PostMessageW", hwnd, ffmpegInstallDoneMessage, 0, 0)
	}()
}
func showFFmpegInstallResult() {
	select {
	case e := <-ffmpegInstallResult:
		clearFFmpegInstallContext()
		busy = false
		if e != nil {
			state("MP4 组件设置失败")
			msg("MP4 组件设置失败：" + e.Error() + "\nGIF 录制无需该组件，仍可使用。")
			return
		}
		state("MP4 组件已启用 · H.264")
		msg("MP4 编码组件已校验并通过本机 H.264 能力检查。以后导出 MP4 无需再选择路径。")
	default:
	}
}

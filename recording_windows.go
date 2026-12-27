package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const recordingDoneMessage = 0x8012

var activeRecording *recordingSpool
var recordingSource func() (image.Image, error)
var exportRecording *recordingSpool
var recordingExportResult = make(chan error, 1)
var recordingOutput string
var reinstallRecordingComponent bool
var manualRecordingComponent bool
var errRecordingComponent = errors.New("MP4 编码组件验证失败")

func recordingSpace(path string) bool {
	var available uint64
	ok := call(k, "GetDiskFreeSpaceExW", w(path), ptr(&available), 0, 0)
	return ok != 0 && available >= recordingReserve
}

func beginRecording(r image.Rectangle) {
	beginRecordingSource(r, func() (image.Image, error) { return capture(r) })
}
func beginRecordingSource(r image.Rectangle, source func() (image.Image, error)) {
	if recording || busy || pickerHandle != 0 || recordingSettingsHandle != 0 || source == nil {
		return
	}
	spool, e := newRecordingSpoolWithPreferences(filepath.Join(os.TempDir(), "QuickSnap-recordings"), recordingPrefs)
	if e != nil {
		msg("无法创建录制临时目录：" + e.Error())
		return
	}
	if !recordingSpace(spool.dir) {
		spool.discard()
		msg("临时磁盘剩余空间不足 512 MB，未开始录制。")
		return
	}
	recRect = r
	recStart = time.Now()
	activeRecording = spool
	recordingSource = source
	recording = true
	gifWasVisible = call(u, "IsWindowVisible", hwnd) != 0
	if gifWasVisible {
		call(u, "ShowWindow", hwnd, 6)
	}
	state("区域录制中 · Ctrl+Alt+G 停止")
	call(u, "SetWindowTextW", hwnd, w("QuickSnap · 区域录制 0 秒"))
	showIndicator(r)
	if indicator == 0 || call(u, "SetTimer", hwnd, 2, spool.preferences.timerMillis(), 0) == 0 {
		discardActiveRecording()
		if gifWasVisible {
			call(u, "ShowWindow", hwnd, 9)
		}
		state("录制未开始")
		msg("无法显示录制状态或启动定时器。为避免无提示录制，已取消。")
		return
	}
	recordNextFrame()
}
func stopRecordingUI() {
	recording = false
	recordingSource = nil
	if indicator != 0 {
		h := indicator
		indicator = 0
		call(u, "DestroyWindow", h)
	}
	call(u, "KillTimer", hwnd, 2)
	call(u, "SetWindowTextW", hwnd, w("QuickSnap 轻截"))
}
func discardActiveRecording() {
	stopRecordingUI()
	if activeRecording != nil {
		activeRecording.discard()
		activeRecording = nil
	}
}
func recordNextFrame() {
	if !recording || activeRecording == nil {
		return
	}
	if !recordingSpace(activeRecording.dir) {
		finishRecording("临时磁盘空间不足，已停止采集；可以保存已录制内容。")
		return
	}
	elapsed := time.Since(recStart)
	im, e := recordingSource()
	if e == nil {
		e = activeRecording.appendFrame(im, elapsed)
	}
	if e != nil {
		finishRecording("录制遇到错误，已停止采集：" + e.Error())
		return
	}
	call(u, "SetWindowTextW", hwnd, w(fmt.Sprintf("QuickSnap · 区域录制 %d 秒", int(elapsed.Seconds()))))
	if indicator != 0 {
		invalidate(indicator)
	}
}

func finishRecording(reason string) {
	if !recording || activeRecording == nil {
		return
	}
	s := activeRecording
	busy = true
	activeRecording = nil
	stopRecordingUI()
	s.stop(time.Since(recStart))
	if gifWasVisible {
		call(u, "ShowWindow", hwnd, 9)
	}
	if reason != "" {
		msg(reason)
	}
	if s.count == 0 {
		s.discard()
		busy = false
		state("没有可保存的录制画面")
		return
	}
	exportRecording = s
	state(fmt.Sprintf("录制结束 · %d×%d，实际 %.1f / 目标 %d FPS", s.width, s.height, measuredFPS(s.count, s.end), s.preferences.FPS))
	chooseRecordingExport()
}

func recordingSavePath() (string, string, bool, bool) {
	buf := make([]uint16, 1024)
	pref := recordingPrefs
	if exportRecording != nil {
		pref = exportRecording.preferences
	}
	index := uint32(1)
	if pref.Format == "mp4" {
		index = 2
	}
	copy(buf, syscall.StringToUTF16("QuickSnap-"+time.Now().Format("20060102-150405")+"."+pref.Format))
	filters := utf16.Encode([]rune("GIF 动图 (*.gif)\x00*.gif\x00MP4 视频 (*.mp4)\x00*.mp4\x00\x00"))
	o := ofn{Owner: hwnd, Filter: ptr(&filters[0]), FilterIndex: index, File: ptr(&buf[0]), MaxFile: uint32(len(buf)), Title: w("保存录制：选择 GIF 或 MP4"), Flags: 0x800 | 2 | 0x80000 | 0x8}
	o.Size = uint32(unsafe.Sizeof(o))
	if call(cm, "GetSaveFileNameW", ptr(&o)) == 0 {
		return "", "", false, false
	}
	p := syscall.UTF16ToString(buf)
	// The selected filter determines format; replace either known video suffix.
	ext := ".gif"
	if o.FilterIndex == 2 {
		ext = ".mp4"
	}
	old := strings.ToLower(filepath.Ext(p))
	if old != ext {
		if old == ".gif" || old == ".mp4" {
			p = strings.TrimSuffix(p, filepath.Ext(p))
		}
		p += ext
	}
	_, statErr := os.Stat(p)
	overwrite := statErr == nil
	if overwrite && !confirm("确认覆盖此完整目标路径？\n"+p) {
		return "", "", false, false
	}
	return p, ext, overwrite, true
}
func selectRecordingFFmpeg() (string, bool) {
	// Never run a PATH candidate or download a dependency automatically.
	msg("如果已经自行安装可信 FFmpeg，可选择本地 ffmpeg.exe。GIF 无需任何额外组件。")
	buf := make([]uint16, 1024)
	filters := utf16.Encode([]rune("FFmpeg (ffmpeg.exe)\x00ffmpeg.exe\x00\x00"))
	o := ofn{Owner: hwnd, Filter: ptr(&filters[0]), FilterIndex: 1, File: ptr(&buf[0]), MaxFile: uint32(len(buf)), Title: w("选择你已安装的 FFmpeg"), Flags: 0x800 | 0x1000 | 0x8 | 0x80000}
	o.Size = uint32(unsafe.Sizeof(o))
	if call(cm, "GetOpenFileNameW", ptr(&o)) == 0 {
		return "", false
	}
	p := syscall.UTF16ToString(buf)
	info, e := os.Stat(p)
	volume := filepath.VolumeName(p)
	if len(volume) != 2 || volume[1] != ':' || e != nil || !info.Mode().IsRegular() || !filepath.IsAbs(p) || !strings.EqualFold(filepath.Base(p), "ffmpeg.exe") {
		msg("请选择本地已安装的 ffmpeg.exe。")
		return "", false
	}
	if !confirm("确认使用此本地程序编码 MP4？\n" + p + "\n录制帧只在本地处理。") {
		return "", false
	}
	return p, true
}

func chooseRecordingExport() {
	if exportRecording == nil {
		return
	}
	busy = true
	for {
		p, ext, overwrite, ok := recordingSavePath()
		if !ok {
			if confirm("取消保存会清除本次录制的临时画面。确认丢弃？") {
				exportRecording.discard()
				exportRecording = nil
				busy = false
				state("已丢弃录制")
				return
			}
			continue
		}
		ff := ""
		managed := false
		install := false
		installCtx := context.Background()
		if ext == ".mp4" {
			if reinstallRecordingComponent {
				if !recordingSpace(cfgDir) {
					msg("剩余磁盘空间不足 512 MB。可保存 GIF。")
					continue
				}
				managed = true
				install = true
				installCtx = startFFmpegInstallContext()
			} else if manualRecordingComponent {
				ff, ok = selectRecordingFFmpeg()
				if !ok {
					manualRecordingComponent = false
					continue
				}
			} else if ffmpegArchiveExists(cfgDir) {
				managed = true
			} else if confirmFFmpegInstall() {
				if !recordingSpace(cfgDir) {
					msg("剩余磁盘空间不足 512 MB。可保存 GIF。")
					continue
				}
				managed = true
				install = true
				installCtx = startFFmpegInstallContext()
			} else {
				if !confirm("不在线安装组件。是否选择你已经安装的本地 FFmpeg？选“否”可返回 GIF/MP4 保存类型。") {
					continue
				}
				ff, ok = selectRecordingFFmpeg()
				if !ok {
					continue
				}
			}
		}
		reinstallRecordingComponent = false
		manualRecordingComponent = false
		state("正在保存录制，请等待…")
		s := exportRecording
		recordingOutput = p
		go func() {
			var e error
			if install {
				e = installFFmpegComponent(installCtx, cfgDir, reportFFmpegProgress)
			}
			cleanup := func() {}
			if e == nil && managed {
				ff, cleanup, e = prepareManagedFFmpeg(cfgDir, reportFFmpegProgress)
				if e == nil {
					e = verifyManagedEncoder(installCtx, ff)
				}
			}
			if install && e == nil {
				e = installCtx.Err()
			}
			if e != nil && managed {
				e = fmt.Errorf("%w：%v", errRecordingComponent, e)
			}
			if install {
				call(u, "PostMessageW", hwnd, ffmpegInstallPhaseDone, 0, 0)
			}
			if e == nil {
				reportFFmpegProgress("正在编码录制，请等待…")
				e = encodeRecordingTo(s, p, ext, ff, overwrite)
			}
			cleanup()
			recordingExportResult <- e
			call(u, "PostMessageW", hwnd, recordingDoneMessage, 0, 0)
		}()
		return
	}
}
func encodeRecordingTo(s *recordingSpool, p, ext, ffmpeg string, overwrite bool) error {
	// Write in the chosen output directory, then atomically replace only on success.
	f, e := os.CreateTemp(filepath.Dir(p), ".quicksnap-*"+ext)
	if e != nil {
		return e
	}
	temp := f.Name()
	defer os.Remove(temp)
	if ext == ".gif" {
		e = s.encodeGIF(f)
		if ce := f.Close(); e == nil {
			e = ce
		}
	} else {
		if e = f.Close(); e != nil {
			return e
		}
		manifest, err := s.concatManifest()
		if err != nil {
			return err
		}
		cmd := hiddenCommand(ffmpeg, recordingMP4ArgsWithPreferences(manifest, temp, s.preferences)...)
		cmd.Dir = s.dir
		e = cmd.Run()
		if e != nil {
			return fmt.Errorf("FFmpeg 编码失败，请检查是否支持 libx264：%w", e)
		}
	}
	if e != nil {
		return e
	}
	fi, e := os.Stat(temp)
	if e != nil {
		return e
	}
	if fi.Size() < 16 {
		return fmt.Errorf("编码输出为空或无效")
	}
	check, e := os.Open(temp)
	if e != nil {
		return e
	}
	var header [12]byte
	_, e = io.ReadFull(check, header[:])
	check.Close()
	if e != nil {
		return e
	}
	if (ext == ".mp4" && string(header[4:8]) != "ftyp") || (ext == ".gif" && string(header[:6]) != "GIF89a") {
		return fmt.Errorf("编码结果格式校验失败")
	}
	if overwrite {
		return os.Rename(temp, p)
	}
	// MoveFileW does not replace an existing target; protect a file created
	// after the save dialog. The generated file is on the same volume.
	ok, _, moveErr := k.NewProc("MoveFileW").Call(w(temp), w(p))
	if ok == 0 {
		return fmt.Errorf("无法创建目标文件（如已存在请另选路径）：%w", moveErr)
	}
	return nil
}
func showRecordingExportResult() {
	var e error
	select {
	case e = <-recordingExportResult:
		clearFFmpegInstallContext()
	default:
		return
	}
	if e != nil {
		state("保存录制失败")
		if errors.Is(e, errRecordingComponent) && ffmpegArchiveExists(cfgDir) {
			if confirm("MP4 组件无法使用：" + e.Error() + "\n是否重新下载安装？本次录制仍保留。") {
				if confirmFFmpegInstall() {
					reinstallRecordingComponent = true
					chooseRecordingExport()
					return
				}
			} else if confirm("是否选择已安装的本地 FFmpeg？选“否”可返回保存 GIF。") {
				manualRecordingComponent = true
				chooseRecordingExport()
				return
			}
		}
		if confirm("保存录制失败：" + e.Error() + "\n是否重新选择保存位置或 GIF 格式？选择“否”将丢弃本次临时录制。若组件校验失败，请先保存 GIF，再在主窗口重新安装 MP4 编码组件。") {
			chooseRecordingExport()
			return
		}
	} else {
		state("录制已保存 · " + filepath.Base(recordingOutput))
	}
	if exportRecording != nil {
		exportRecording.discard()
		exportRecording = nil
	}
	busy = false
}

func startWindowRecording() {
	if recording {
		finishGIF()
		return
	}
	if busy || overlay != 0 || editor != 0 {
		return
	}
	openWindowPicker(beginWindowRecording)
}
func beginWindowRecording(target captureWindowTarget) {
	r, e := windowTargetBounds(target)
	if e != nil {
		msg(e.Error())
		return
	}
	beginRecordingSource(r, func() (image.Image, error) { return captureWindow(target) })
}

func recordingIndicatorText() string {
	if activeRecording == nil {
		return "录制 · 点击停止"
	}
	t := time.Since(recStart)
	return fmt.Sprintf("● %02ds  实际 %.1f / 目标 %d FPS · 点击停止", int(t.Seconds()), measuredFPS(activeRecording.count, t), activeRecording.preferences.FPS)
}

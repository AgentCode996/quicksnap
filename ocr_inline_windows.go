package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

var ocrMode, ocrDragging bool
var ocrWords []ocrWord
var ocrAnchor, ocrEnd = -1, -1
var ocrHint string

type inlineOCRResult struct {
	source *image.RGBA
	words  []ocrWord
	err    error
}

var inlineOCRDone = make(chan inlineOCRResult, 1)

func resetInlineOCR() {
	if ocrDragging {
		call(u, "ReleaseCapture")
	}
	ocrDragging = false
	ocrMode = false
	ocrWords = nil
	ocrAnchor, ocrEnd = -1, -1
	ocrHint = ""
}
func leaveOCRMode() {
	if ocrDragging {
		call(u, "ReleaseCapture")
	}
	ocrDragging = false
	ocrMode = false
	ocrAnchor, ocrEnd = -1, -1
	invalidate(editor)
}
func runInlineOCR(target func() (string, error)) {
	if busy || base == nil || editor == 0 {
		return
	}
	busy = true
	ocrMode = true
	ocrWords = nil
	ocrAnchor, ocrEnd = -1, -1
	ocrHint = "本地识别中，请稍候…"
	source := base
	// Base pixels are immutable after capture; marks are rendered separately.
	invalidate(editor)
	go func() {
		result := inlineOCRResult{source: source}
		defer func() { inlineOCRDone <- result; call(u, "PostMessageW", hwnd, uintptr(appMsg), 0, 0) }()
		exe, e := target()
		if e != nil {
			result.err = e
			return
		}
		// PNG via stdin, no screenshot written to temporary or permanent storage.
		var encoded bytes.Buffer
		if e = png.Encode(&encoded, source); e != nil {
			result.err = e
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "stdin", "stdout", "--tessdata-dir", filepath.Join(filepath.Dir(exe), "tessdata"), "-l", "chi_sim+eng", "--psm", "6", "-c", "tessedit_create_tsv=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		cmd.Stdin = &encoded
		b, e := cmd.Output()
		if e != nil {
			result.err = fmt.Errorf("本地文字识别失败：%v", e)
			return
		}
		result.words, result.err = parseOCRTSV(string(b), source.Bounds())
	}()
}
func finishInlineOCR() {
	busy = false
	var result inlineOCRResult
	select {
	case result = <-inlineOCRDone:
	default:
		return
	}
	if editor == 0 || base != result.source {
		return
	}
	ocrWords = result.words
	if result.err != nil {
		ocrHint = "识别失败：" + result.err.Error()
	} else if len(ocrWords) == 0 {
		ocrHint = "未识别到文字，可返回标注或重新识别。"
	} else {
		ocrHint = fmt.Sprintf("已识别 %d 个词块 · 点击或拖选文字，Ctrl+C 复制 · 复制全部", len(ocrWords))
	}
	invalidate(editor)
}
func startOCRSelect(p image.Point) bool {
	if !ocrMode {
		return false
	}
	if base == nil || !p.In(preview) {
		return true
	}
	j := ocrWordAt(ocrWords, p, base.Bounds(), preview, false)
	ocrAnchor, ocrEnd = j, j
	if j >= 0 {
		ocrDragging = true
		call(u, "SetCapture", editor)
	}
	invalidate(editor)
	return true
}
func updateOCRSelect(p image.Point) bool {
	if !ocrMode {
		return false
	}
	if ocrDragging && base != nil {
		j := ocrWordAt(ocrWords, p, base.Bounds(), preview, true)
		if j != ocrEnd {
			ocrEnd = j
			invalidate(editor)
		}
	}
	return true
}
func stopOCRSelect(p image.Point) bool {
	if !ocrDragging {
		return false
	}
	updateOCRSelect(p)
	ocrDragging = false
	call(u, "ReleaseCapture")
	invalidate(editor)
	return true
}
func copyOCRText(all bool) {
	a, b := ocrAnchor, ocrEnd
	if all {
		a, b = 0, len(ocrWords)-1
	}
	text := ocrSelectedText(ocrWords, a, b)
	if text == "" {
		ocrHint = "请先点击或拖选需要复制的文字"
		invalidate(editor)
		return
	}
	if e := clipboard(editor, map[uintptr][]byte{13: utfBytes(text)}); e != nil {
		ocrHint = "剪贴板不可用，请重试"
	} else {
		ocrHint = "文字已复制 · 可继续选择或返回标注"
	}
	invalidate(editor)
}
func drawOCRSelection(im *image.RGBA, src, dst image.Rectangle) {
	if !ocrMode {
		return
	}
	// Draw an unobtrusive outline; blend a blue highlight into a private
	// preview copy only, never alter the original image or export.
	for j, v := range ocrWords {
		r := ocrDisplayBox(v.Box, src, dst)
		if r.Empty() {
			continue
		}
		if ocrAnchor >= 0 && ocrEnd >= 0 && j >= min(ocrAnchor, ocrEnd) && j <= max(ocrAnchor, ocrEnd) {
			local := r.Sub(dst.Min).Intersect(im.Bounds())
			for y := local.Min.Y; y < local.Max.Y; y++ {
				for x := local.Min.X; x < local.Max.X; x++ {
					off := im.PixOffset(x, y)
					im.Pix[off] = uint8((uint16(im.Pix[off])*2 + 45) / 3)
					im.Pix[off+1] = uint8((uint16(im.Pix[off+1])*2 + 147) / 3)
					im.Pix[off+2] = uint8((uint16(im.Pix[off+2])*2 + 245) / 3)
				}
			}
		}
	}
}
func drawOCRBoxes(dc uintptr) {
	if !ocrMode || base == nil {
		return
	}
	for _, v := range ocrWords {
		r := ocrDisplayBox(v.Box, base.Bounds(), preview)
		if !r.Empty() {
			stroke(dc, r, rgb(36, 120, 210))
		}
	}
}

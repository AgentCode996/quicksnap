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
var ocrRevision uint64
var ocrFingerprint [32]byte
var ocrCancel context.CancelFunc

type inlineOCRResult struct {
	source      *image.RGBA
	revision    uint64
	fingerprint [32]byte
	words       []ocrWord
	err         error
}

var inlineOCRDone = make(chan inlineOCRResult, 1)

func resetInlineOCR() {
	ocrRevision++
	if ocrCancel != nil {
		ocrCancel()
		ocrCancel = nil
	}
	if ocrDragging {
		call(u, "ReleaseCapture")
	}
	ocrDragging = false
	ocrMode = false
	ocrWords = nil
	ocrAnchor, ocrEnd = -1, -1
	ocrHint = ""
}
func invalidateOCRForMarkChange() {
	resetInlineOCR()
	invalidate(editor)
}
func ocrMatchesCurrent() bool {
	return base != nil && active == nil && ocrFingerprint == markFingerprint(marks)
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
	source, exportErr := canonicalExportImage()
	if exportErr != nil {
		ocrHint = exportErr.Error()
		ocrMode = true
		invalidate(editor)
		return
	}
	busy = true
	ocrMode = true
	ocrWords = nil
	ocrAnchor, ocrEnd = -1, -1
	ocrHint = "本地识别中，请稍候…"
	originalIdentity := base
	ocrRevision++
	revision := ocrRevision
	fingerprint := markFingerprint(marks)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	ocrCancel = cancel
	// OCR receives only the canonical masked image, never base.
	invalidate(editor)
	go func() {
		result := inlineOCRResult{source: originalIdentity, revision: revision, fingerprint: fingerprint}
		defer cancel()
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
	ocrCancel = nil
	if editor == 0 || base != result.source || !ocrMatchesRevision(result.revision, ocrRevision, result.fingerprint, marks) || active != nil {
		invalidate(editor)
		return
	}
	ocrFingerprint = result.fingerprint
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
	if !ocrMatchesCurrent() {
		resetInlineOCR()
		ocrMode = true
		ocrHint = "标注已改变，请重新识别遮挡后的文字"
		invalidate(editor)
		return
	}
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
	if !ocrMode || !ocrMatchesCurrent() {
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
	if !ocrMode || base == nil || !ocrMatchesCurrent() {
		return
	}
	for _, v := range ocrWords {
		r := ocrDisplayBox(v.Box, base.Bounds(), preview)
		if !r.Empty() {
			stroke(dc, r, rgb(36, 120, 210))
		}
	}
}

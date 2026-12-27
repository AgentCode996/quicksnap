package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var ocrExePath string

func locateExternalOCR() (string, error) {
	candidates := []string{ocrExePath}
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		if dir := os.Getenv(name); dir != "" {
			candidates = append(candidates, filepath.Join(dir, "Tesseract-OCR", "tesseract.exe"))
			if name == "LOCALAPPDATA" {
				candidates = append(candidates, filepath.Join(dir, "Programs", "Tesseract-OCR", "tesseract.exe"))
			}
		}
	}
	if path, e := exec.LookPath("tesseract.exe"); e == nil && filepath.IsAbs(path) {
		candidates = append(candidates, path)
	}
	for _, p := range candidates {
		if p != "" {
			if valid, e := validateExternalOCR(p); e == nil {
				return valid, nil
			}
		}
	}
	return "", fmt.Errorf("未找到带简体中文和英文语言包的 Tesseract OCR")
}
func configureExternalOCR() (string, error) {
	if p, e := locateExternalOCR(); e == nil {
		return p, nil
	}
	if !confirm("公开版不捆绑第三方 OCR。请按官方安装说明安装 Tesseract 和 chi_sim、eng 语言数据：\n" + ocrInstallGuide + "\n\n已安装？选择 tesseract.exe。取消不影响截图、标注、压缩和 GIF。") {
		return "", fmt.Errorf("已取消 OCR 配置")
	}
	buf := make([]uint16, 1024)
	filter := append(syscall.StringToUTF16("Tesseract OCR (tesseract.exe)"), syscall.StringToUTF16("tesseract.exe")...)
	filter = append(filter, 0)
	o := ofn{Owner: editor, File: pin(unsafe.Pointer(&buf[0])), Filter: pin(unsafe.Pointer(&filter[0])), MaxFile: 1024, FilterIndex: 1, Title: w("选择已从官方来源安装的 tesseract.exe"), Flags: 0x80000 | 0x1000 | 0x800 | 8}
	o.Size = uint32(unsafe.Sizeof(o))
	if call(cm, "GetOpenFileNameW", ptr(&o)) == 0 {
		return "", fmt.Errorf("已取消 OCR 配置")
	}
	p, e := validateExternalOCR(syscall.UTF16ToString(buf))
	if e != nil {
		return "", e
	}
	ocrExePath = p
	saveConfig()
	return p, nil
}

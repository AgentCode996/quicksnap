package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ocrInstallGuide = "https://tesseract-ocr.github.io/tessdoc/Installation.html"
const ocrLanguageGuide = "https://github.com/tesseract-ocr/tessdata_fast"

// Only use a separately installed OCR executable and the user's own local
// language data. No third-party binaries are bundled or downloaded by QuickSnap.
func validateExternalOCR(path string) (string, error) {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), "tesseract.exe") {
		return "", fmt.Errorf("请选择已安装 Tesseract 的 tesseract.exe 完整路径")
	}
	path = filepath.Clean(path)
	info, e := os.Stat(path)
	if e != nil || info.IsDir() {
		return "", fmt.Errorf("找不到已安装的 tesseract.exe")
	}
	data := filepath.Join(filepath.Dir(path), "tessdata")
	for _, lang := range []string{"chi_sim", "eng"} {
		fi, e := os.Stat(filepath.Join(data, lang+".traineddata"))
		if e != nil || fi.IsDir() || fi.Size() == 0 {
			return "", fmt.Errorf("缺少 %s.traineddata，请按官方说明安装语言数据", lang)
		}
	}
	return path, nil
}

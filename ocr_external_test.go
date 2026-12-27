package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExternalOCRValidation(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "tesseract.exe")
	if _, e := validateExternalOCR("tesseract.exe"); e == nil {
		t.Fatal("relative path accepted")
	}
	if e := os.WriteFile(exe, []byte("synthetic test file"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := validateExternalOCR(exe); e == nil {
		t.Fatal("missing language files accepted")
	}
	data := filepath.Join(d, "tessdata")
	os.Mkdir(data, 0700)
	for _, lang := range []string{"chi_sim", "eng"} {
		if e := os.WriteFile(filepath.Join(data, lang+".traineddata"), []byte("synthetic language file"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if got, e := validateExternalOCR(exe); e != nil || got != exe {
		t.Fatal(got, e)
	}
	if _, e := validateExternalOCR(filepath.Join(d, "other.exe")); e == nil {
		t.Fatal("unexpected executable accepted")
	}
}

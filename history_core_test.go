package main

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryDefaultOffCanonicalAndClearScope(t *testing.T) {
	root := t.TempDir()
	store := historyStore{root}
	raw := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			raw.SetRGBA(x, y, color.RGBA{254, 1, 5, 255})
		}
	}
	if store.enabled() {
		t.Fatal("history unexpectedly enabled")
	}
	if saved, e := store.appendImage(raw, time.Now()); e != nil || saved {
		t.Fatalf("disabled history wrote: %v %v", saved, e)
	}
	if entries, e := os.ReadDir(root); e != nil || len(entries) != 0 {
		t.Fatalf("disabled history created files %v %v", entries, e)
	}
	if e := store.setEnabled(true); e != nil {
		t.Fatal(e)
	}
	flattened := canonicalImage(raw, []Mark{{Kind: "redact", Points: []image.Point{image.Pt(0, 0), image.Pt(39, 29)}}})
	if saved, e := store.appendImage(flattened, time.Now()); e != nil || !saved {
		t.Fatalf("append: %v %v", saved, e)
	}
	entries, e := store.entries()
	if e != nil || len(entries) != 1 {
		t.Fatalf("entries %v %v", entries, e)
	}
	restored, e := store.open(entries[0].name)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(restored.Pix, flattened.Pix) || bytes.Equal(restored.Pix, raw.Pix) {
		t.Fatal("history must contain only canonical flattened pixels")
	}
	unrelated := filepath.Join(store.directory(), "user-file.txt")
	if e = os.WriteFile(unrelated, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = store.delete("../outside.png"); e == nil {
		t.Fatal("arbitrary deletion accepted")
	}
	if e = store.setEnabled(false); e != nil {
		t.Fatal(e)
	}
	if saved, e := store.appendImage(raw, time.Now()); e != nil || saved {
		t.Fatalf("disabled append: %v %v", saved, e)
	}
	if e = store.clear(); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(unrelated); e != nil {
		t.Fatal("clear removed unrelated file")
	}
	if entries, e = store.entries(); e != nil || len(entries) != 0 {
		t.Fatalf("clear failed: %v %v", entries, e)
	}
}
func TestHistoryRetentionAndLinkRefusal(t *testing.T) {
	root := t.TempDir()
	store := historyStore{root}
	if e := store.setEnabled(true); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	im := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for n := 0; n < 52; n++ {
		if saved, e := store.appendImage(im, now); e != nil || !saved {
			t.Fatalf("append %d: %v %v", n, saved, e)
		}
	}
	rows, e := store.entries()
	if e != nil || len(rows) != historyMaxCount {
		t.Fatalf("retention count %d %v", len(rows), e)
	}
	old := filepath.Join(store.directory(), rows[len(rows)-1].name)
	if e = os.Chtimes(old, now.Add(-8*24*time.Hour), now.Add(-8*24*time.Hour)); e != nil {
		t.Fatal(e)
	}
	if e = store.prune(now); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Lstat(old); !os.IsNotExist(e) {
		t.Fatalf("expired image not removed: %v", e)
	}
	outside := filepath.Join(root, "outside.png")
	if e = os.WriteFile(outside, []byte("preserve"), 0600); e != nil {
		t.Fatal(e)
	}
	name := "qs-20200101T000000.000000000Z-0123456789abcdef.png"
	link := filepath.Join(store.directory(), name)
	if e = os.Symlink(outside, link); e == nil {
		if _, e = store.open(name); e == nil {
			t.Fatal("link followed")
		}
		if e = store.delete(name); e == nil {
			t.Fatal("link deleted")
		}
		if e = store.clear(); e != nil {
			t.Fatal(e)
		}
		if data, e := os.ReadFile(outside); e != nil || string(data) != "preserve" {
			t.Fatal("outside file changed")
		}
	}
}

func TestHistoryByteBudget(t *testing.T) {
	store := historyStore{t.TempDir()}
	if e := store.setEnabled(true); e != nil {
		t.Fatal(e)
	}
	if e := store.ensureDir(); e != nil {
		t.Fatal(e)
	}
	old := filepath.Join(store.directory(), "qs-20200101T000000.000000000Z-0123456789abcdef.png")
	f, e := os.Create(old)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(historyMaxBytes - 1); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	now := time.Now()
	mtime := now.Add(-time.Hour)
	if e = os.Chtimes(old, mtime, mtime); e != nil {
		t.Fatal(e)
	}
	if saved, e := store.appendImage(image.NewRGBA(image.Rect(0, 0, 2, 2)), now); e != nil || !saved {
		t.Fatalf("append %v %v", saved, e)
	}
	rows, e := store.entries()
	if e != nil || len(rows) != 1 {
		t.Fatalf("byte retention %v %v", rows, e)
	}
	if rows[0].name == filepath.Base(old) {
		t.Fatal("new image discarded instead of older oversized allocation")
	}
}

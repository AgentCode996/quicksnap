package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const historyMaxCount = 50
const historyMaxBytes int64 = 100 << 20
const historyMaxAge = 7 * 24 * time.Hour

type historyStore struct{ root string }
type historyEntry struct {
	name     string
	size     int64
	modified time.Time
}

var historyName = regexp.MustCompile(`^qs-[0-9]{8}T[0-9]{6}\.[0-9]{9}Z-[a-f0-9]{16}\.png$`)

const historyFlag = "local-history-enabled"

func safeHistoryDir(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("历史目录不是绝对路径")
	}
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		fi, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 || historyReparse(fi) {
			return fmt.Errorf("历史目录或上级为链接或非普通目录，拒绝访问")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return nil
}
func safeHistoryFile(path string) (os.FileInfo, error) {
	fi, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !fi.Mode().IsRegular() || fi.Mode()&os.ModeSymlink != 0 || historyReparse(fi) {
		return nil, fmt.Errorf("拒绝访问历史链接或非普通文件")
	}
	return fi, nil
}
func openHistoryRegular(path string) (*os.File, error) {
	before, e := safeHistoryFile(path)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	after, e := f.Stat()
	if e != nil || !after.Mode().IsRegular() || historyReparse(after) || !os.SameFile(before, after) {
		f.Close()
		return nil, fmt.Errorf("历史文件已改变，拒绝访问")
	}
	return f, nil
}
func (s historyStore) directory() string { return filepath.Join(s.root, "history") }
func (s historyStore) enabled() bool {
	if safeHistoryDir(s.root) != nil {
		return false
	}
	f, e := openHistoryRegular(filepath.Join(s.root, historyFlag))
	if e != nil {
		return false
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 32))
	return e == nil && string(data) == "enabled\n"
}
func (s historyStore) setEnabled(enabled bool) error {
	if e := safeHistoryDir(s.root); e != nil {
		if !os.IsNotExist(e) {
			return e
		}
		if !enabled {
			return nil
		}
		if e = safeHistoryDir(filepath.Dir(s.root)); e != nil {
			return e
		}
		if e = os.Mkdir(s.root, 0700); e != nil && !os.IsExist(e) {
			return e
		}
		if e = safeHistoryDir(s.root); e != nil {
			return e
		}
	}
	path := filepath.Join(s.root, historyFlag)
	if _, e := safeHistoryFile(path); e != nil && !os.IsNotExist(e) {
		return e
	}
	if !enabled {
		e := os.Remove(path)
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	if s.enabled() {
		return nil
	}
	f, e := os.CreateTemp(s.root, ".qs-history-setting-")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, e = f.WriteString("enabled\n")
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = safeHistoryDir(s.root); e != nil {
		return e
	}
	if _, e = safeHistoryFile(path); e != nil && !os.IsNotExist(e) {
		return e
	}
	return os.Rename(tmp, path)
}
func (s historyStore) ensureDir() error {
	if e := safeHistoryDir(s.root); e != nil {
		return e
	}
	p := s.directory()
	if e := os.Mkdir(p, 0700); e != nil && !os.IsExist(e) {
		return e
	}
	return safeHistoryDir(p)
}
func (s historyStore) entries() ([]historyEntry, error) {
	if e := safeHistoryDir(s.root); os.IsNotExist(e) {
		return nil, nil
	} else if e != nil {
		return nil, e
	}
	dir := s.directory()
	if e := safeHistoryDir(dir); os.IsNotExist(e) {
		return nil, nil
	} else if e != nil {
		return nil, e
	}
	dirs, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	var result []historyEntry
	for _, v := range dirs {
		if !historyName.MatchString(v.Name()) {
			continue
		}
		fi, e := safeHistoryFile(filepath.Join(dir, v.Name()))
		if e != nil {
			continue
		}
		result = append(result, historyEntry{v.Name(), fi.Size(), fi.ModTime()})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].modified.Equal(result[j].modified) {
			return result[i].name > result[j].name
		}
		return result[i].modified.After(result[j].modified)
	})
	return result, nil
}
func (s historyStore) delete(name string) error {
	if !historyName.MatchString(name) {
		return fmt.Errorf("非法历史文件名")
	}
	if e := safeHistoryDir(s.root); e != nil {
		return e
	}
	if e := safeHistoryDir(s.directory()); e != nil {
		return e
	}
	p := filepath.Join(s.directory(), name)
	if _, e := safeHistoryFile(p); e != nil {
		return e
	}
	return os.Remove(p)
}
func (s historyStore) clear() error {
	list, e := s.entries()
	if e != nil {
		return e
	}
	for _, entry := range list {
		if e = s.delete(entry.name); e != nil {
			return e
		}
	}
	return nil
}
func (s historyStore) prune(now time.Time) error {
	list, e := s.entries()
	if e != nil {
		return e
	}
	count := 0
	var total int64
	for _, entry := range list {
		if now.Sub(entry.modified) > historyMaxAge || count >= historyMaxCount || entry.size > historyMaxBytes-total {
			if e = s.delete(entry.name); e != nil {
				return e
			}
		} else {
			count++
			total += entry.size
		}
	}
	return nil
}

type historyLimitWriter struct {
	w         io.Writer
	remaining int64
}

func (w *historyLimitWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, fmt.Errorf("历史 PNG 超出 100 MB 上限")
	}
	n, e := w.w.Write(p)
	w.remaining -= int64(n)
	return n, e
}

// Caller must pass the already flattened canonical image on explicit save/copy.
func (s historyStore) appendImage(im *image.RGBA, now time.Time) (bool, error) {
	if !s.enabled() {
		return false, nil
	}
	if im == nil || im.Bounds().Empty() {
		return false, fmt.Errorf("无可保存的历史图像")
	}
	if e := s.ensureDir(); e != nil {
		return false, e
	}
	if e := s.prune(now); e != nil {
		return false, e
	}
	id := make([]byte, 8)
	if _, e := rand.Read(id); e != nil {
		return false, e
	}
	name := "qs-" + now.UTC().Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(id) + ".png"
	dst := filepath.Join(s.directory(), name)
	f, e := os.CreateTemp(s.directory(), ".qs-history-image-")
	if e != nil {
		return false, e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	e = png.Encode(&historyLimitWriter{f, historyMaxBytes}, im)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return false, e
	}
	if ce != nil {
		return false, ce
	}
	if !s.enabled() {
		return false, nil
	}
	if e = safeHistoryDir(s.directory()); e != nil {
		return false, e
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		return false, fmt.Errorf("历史文件名冲突")
	}
	if e = os.Rename(tmp, dst); e != nil {
		return false, e
	}
	if e = s.prune(now); e != nil {
		return true, e
	}
	return true, nil
}
func (s historyStore) open(name string) (*image.RGBA, error) {
	if !historyName.MatchString(name) {
		return nil, fmt.Errorf("非法历史文件名")
	}
	if e := safeHistoryDir(s.root); e != nil {
		return nil, e
	}
	if e := safeHistoryDir(s.directory()); e != nil {
		return nil, e
	}
	f, e := openHistoryRegular(filepath.Join(s.directory(), name))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || fi.Size() > historyMaxBytes {
		return nil, fmt.Errorf("历史 PNG 大小异常")
	}
	c, e := png.DecodeConfig(io.LimitReader(f, historyMaxBytes))
	if e != nil || c.Width <= 0 || c.Height <= 0 || int64(c.Width)*int64(c.Height) > 32000000 {
		return nil, fmt.Errorf("历史 PNG 尺寸异常")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	im, e := png.Decode(io.LimitReader(f, historyMaxBytes))
	if e != nil {
		return nil, e
	}
	return cloneRGBA(im), nil
}

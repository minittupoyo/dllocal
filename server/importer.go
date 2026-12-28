package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/nwaples/rardecode/v2"
	"golang.org/x/text/encoding/japanese"
)

type apiErr struct {
	Status int
	Msg    string
}

func (e *apiErr) Error() string { return e.Msg }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

var idRe = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])((?:RJ|RE|VJ|BJ)\d{6,8})(?:[^0-9]|$)`)

func findProductID(texts ...string) string {
	for _, t := range texts {
		if m := idRe.FindStringSubmatch(t); m != nil {
			return strings.ToUpper(m[1])
		}
	}
	return ""
}

// entryName returns the entry name, decoding Shift-JIS names that lack the UTF-8 flag.
func entryName(f *zip.File) string {
	name := f.Name
	if !utf8.ValidString(name) {
		if dec, err := japanese.ShiftJIS.NewDecoder().String(name); err == nil {
			return dec
		}
	}
	return name
}

func openZip(path string) (*zip.ReadCloser, error) {
	zr, err := zip.OpenReader(path)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	return zr, nil
}

type entry struct {
	name string
	size int64
}

// progress throttles extraction progress reports.
type progress struct {
	mu             sync.Mutex
	total, written int64
	last           time.Time
	report         func(float64, string)
}

func (p *progress) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.written += int64(len(b))
	if p.report != nil && p.total > 0 && time.Since(p.last) > 200*time.Millisecond {
		p.last = time.Now()
		p.report(float64(p.written)/float64(p.total), "展開中")
	}
	return len(b), nil
}

// safeTarget maps an archive entry name to a path under dest, rejecting traversal.
func safeTarget(dest, name string) (string, bool) {
	var parts []string
	for _, p := range strings.Split(strings.ReplaceAll(name, "\\", "/"), "/") {
		switch p {
		case "", ".":
		case "..":
			return "", false
		default:
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return filepath.Join(append([]string{dest}, parts...)...), true
}

func writeFile(target string, src io.Reader, buf []byte, p *progress) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.CopyBuffer(io.MultiWriter(out, p), src, buf); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type extractJob struct {
	target string
	open   func() (io.ReadCloser, error)
}

// extractParallel writes jobs concurrently, stopping at the first error.
func extractParallel(jobs []extractJob, p *progress) error {
	// Entries sharing a target must not be written at once; the last one wins.
	last := map[string]int{}
	for i, j := range jobs {
		last[j.target] = i
	}
	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
		stop  atomic.Bool
	)
	ch := make(chan extractJob)
	for range min(runtime.GOMAXPROCS(0), len(last)) {
		wg.Go(func() {
			buf := make([]byte, 1<<20)
			for j := range ch {
				if stop.Load() {
					continue
				}
				src, err := j.open()
				if err == nil {
					err = writeFile(j.target, src, buf, p)
					src.Close()
				}
				if err != nil {
					once.Do(func() { first = err })
					stop.Store(true)
				}
			}
		})
	}
	for i, j := range jobs {
		if last[j.target] == i {
			ch <- j
		}
	}
	close(ch)
	wg.Wait()
	return first
}

// archive abstracts zip and RAR (including self-extracting .exe).
type archive interface {
	entries() []entry
	extract(dest string, p *progress) error
	// sources lists the files read by extract (all volumes for split RAR).
	sources() []string
	Close() error
}

func openArchive(path string) (archive, error) {
	if zr, err := openZip(path); err == nil {
		return zipArchive{zr, path}, nil
	}
	files, err := rardecode.List(path)
	if err != nil {
		return nil, err
	}
	return &rarArchive{path: path, files: files}, nil
}

type zipArchive struct {
	*zip.ReadCloser
	path string
}

func (z zipArchive) sources() []string { return []string{z.path} }

func (z zipArchive) entries() []entry {
	var es []entry
	for _, f := range z.File {
		if !f.FileInfo().IsDir() {
			es = append(es, entry{entryName(f), int64(f.UncompressedSize64)})
		}
	}
	return es
}

func (z zipArchive) extract(dest string, p *progress) error {
	var jobs []extractJob
	for _, f := range z.File {
		name := entryName(f)
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if target, ok := safeTarget(dest, name); ok {
			jobs = append(jobs, extractJob{target, f.Open})
		}
	}
	return extractParallel(jobs, p)
}

type rarArchive struct {
	path  string
	files []*rardecode.File
	read  []string
}

func (r *rarArchive) Close() error { return nil }

func (r *rarArchive) sources() []string { return r.read }

// recordFS records the files opened, which are all volumes of the archive.
type recordFS struct {
	fs.FS
	dir    string
	mu     *sync.Mutex
	opened *[]string
}

func (f recordFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err == nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		if p := filepath.Join(f.dir, name); !slices.Contains(*f.opened, p) {
			*f.opened = append(*f.opened, p)
		}
	}
	return file, err
}

func (r *rarArchive) entries() []entry {
	var es []entry
	for _, f := range r.files {
		if !f.IsDir {
			es = append(es, entry{f.Name, max(f.UnPackedSize, 0)})
		}
	}
	return es
}

func (r *rarArchive) extract(dest string, p *progress) error {
	// Solid files depend on the preceding ones, so they can only be read in order.
	if slices.ContainsFunc(r.files, func(f *rardecode.File) bool { return f.Solid || f.Encrypted }) {
		return r.extractSequential(dest, p)
	}
	return r.extractParallel(dest, p)
}

func (r *rarArchive) extractParallel(dest string, p *progress) error {
	// List again through recordFS to record the volumes.
	dir := filepath.Dir(r.path)
	var mu sync.Mutex
	rfs := recordFS{os.DirFS(dir), dir, &mu, &r.read}
	files, err := rardecode.List(filepath.Base(r.path), rardecode.FileSystem(rfs))
	if err != nil {
		return err
	}
	var jobs []extractJob
	for _, f := range files {
		if f.IsDir || f.LinkType != rardecode.LinkTypeNone {
			continue
		}
		if target, ok := safeTarget(dest, f.Name); ok {
			jobs = append(jobs, extractJob{target, f.Open})
		}
	}
	return extractParallel(jobs, p)
}

func (r *rarArchive) extractSequential(dest string, p *progress) error {
	dir := filepath.Dir(r.path)
	rfs := recordFS{os.DirFS(dir), dir, new(sync.Mutex), &r.read}
	rc, err := rardecode.OpenReader(filepath.Base(r.path), rardecode.FileSystem(rfs))
	if err != nil {
		return err
	}
	defer rc.Close()
	buf := make([]byte, 1<<20)
	for {
		h, err := rc.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Encrypted {
			return errors.New("パスワード付きは非対応です")
		}
		if h.IsDir || h.LinkType != rardecode.LinkTypeNone {
			continue
		}
		target, ok := safeTarget(dest, h.Name)
		if !ok {
			continue
		}
		if err := writeFile(target, rc, buf, p); err != nil {
			return err
		}
	}
}

func (a *App) importArchive(path, displayName string, report func(float64, string)) (Work, []string, error) {
	ar, err := openArchive(path)
	if err != nil {
		return Work{}, nil, &apiErr{http.StatusBadRequest, displayName + ": zip/rar/自己解凍exeではありません"}
	}
	defer ar.Close()
	es := ar.entries()

	stem := strings.TrimSuffix(displayName, filepath.Ext(displayName))
	texts := []string{displayName}
	for i, e := range es {
		if i >= 50 {
			break
		}
		texts = append(texts, e.name)
	}
	pid := findProductID(texts...)
	if pid != "" {
		var dup int64
		if a.db.QueryRow("SELECT id FROM works WHERE product_id=?", pid).Scan(&dup) == nil {
			return Work{}, nil, &apiErr{http.StatusConflict, pid + " は既に登録されています"}
		}
	}
	res, err := a.db.Exec("INSERT INTO works (product_id, title, source_file, added_at) VALUES (?,?,?,?)",
		nullable(pid), stem, displayName, time.Now().Format("2006-01-02T15:04:05"))
	if err != nil {
		return Work{}, nil, err
	}
	id, _ := res.LastInsertId()
	dest := filepath.Join(a.lib, "w"+itoa(id))
	p := &progress{report: report, last: time.Now()}
	for _, e := range es {
		p.total += e.size
	}
	err = ar.extract(dest, p)
	size := p.written
	if err != nil {
		os.RemoveAll(dest)
		a.db.Exec("DELETE FROM works WHERE id=?", id)
		return Work{}, nil, &apiErr{http.StatusInternalServerError, fmt.Sprintf("%s: 展開に失敗しました (%v)", displayName, err)}
	}
	a.db.Exec("UPDATE works SET size=? WHERE id=?", size, id)
	if pid != "" {
		if report != nil {
			report(1, "メタデータ取得中")
		}
		a.applyMeta(id, pid)
	}
	go a.durations(id, a.workFiles(id))
	a.enqueueConvert(id)
	work, err := a.getWork(id)
	return work, ar.sources(), err
}

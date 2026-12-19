package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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

func extract(zr *zip.ReadCloser, dest string) (int64, error) {
	var total int64
	buf := make([]byte, 1<<20)
	for _, f := range zr.File {
		name := strings.ReplaceAll(entryName(f), "\\", "/")
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		var parts []string
		bad := false
		for _, p := range strings.Split(name, "/") {
			switch p {
			case "", ".":
			case "..":
				bad = true
			default:
				parts = append(parts, p)
			}
		}
		if bad || len(parts) == 0 {
			continue
		}
		target := filepath.Join(append([]string{dest}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return total, err
		}
		if err := writeEntry(f, target, buf); err != nil {
			return total, err
		}
		total += int64(f.UncompressedSize64)
	}
	return total, nil
}

func writeEntry(f *zip.File, target string, buf []byte) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.CopyBuffer(out, src, buf); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (a *App) importZip(zipPath, displayName string) (Work, error) {
	zr, err := openZip(zipPath)
	if err != nil {
		return Work{}, &apiErr{http.StatusBadRequest, displayName + ": zipファイルではありません"}
	}
	defer zr.Close()

	stem := strings.TrimSuffix(displayName, filepath.Ext(displayName))
	texts := []string{displayName}
	for i, f := range zr.File {
		if i >= 50 {
			break
		}
		texts = append(texts, entryName(f))
	}
	pid := findProductID(texts...)
	if pid != "" {
		var dup int64
		if a.db.QueryRow("SELECT id FROM works WHERE product_id=?", pid).Scan(&dup) == nil {
			return Work{}, &apiErr{http.StatusConflict, pid + " は既に登録されています"}
		}
	}
	res, err := a.db.Exec("INSERT INTO works (product_id, title, source_file, added_at) VALUES (?,?,?,?)",
		nullable(pid), stem, displayName, time.Now().Format("2006-01-02T15:04:05"))
	if err != nil {
		return Work{}, err
	}
	id, _ := res.LastInsertId()
	dest := filepath.Join(a.lib, "w"+itoa(id))
	size, err := extract(zr, dest)
	if err != nil {
		os.RemoveAll(dest)
		a.db.Exec("DELETE FROM works WHERE id=?", id)
		return Work{}, &apiErr{http.StatusInternalServerError, fmt.Sprintf("%s: 展開に失敗しました (%v)", displayName, err)}
	}
	a.db.Exec("UPDATE works SET size=? WHERE id=?", size, id)
	if pid != "" {
		a.applyMeta(id, pid)
	}
	return a.getWork(id)
}

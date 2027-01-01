package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var errNotConvertible = errors.New("not a WAV that can be converted to FLAC")

// converter turns the library's WAV files into FLAC, one at a time in the background.
type converter struct {
	ffmpeg string
	mode   string // "all" (or empty), "int" to leave float WAVs, or "off"
	mu     sync.Mutex
	queue  []int64
	wake   chan struct{} // nil until started
	// files serializes placing a converted file with deleting its work.
	files sync.Mutex
}

// convertMode parses WAV_TO_FLAC. Unknown values disable conversion, since it deletes the WAVs.
func convertMode(v string) string {
	switch v {
	case "all", "int", "off":
		return v
	}
	log.Printf("WARNING: WAV_TO_FLAC=%q は不正なため、WAVのFLAC変換は無効です (all / int / off)", v)
	return "off"
}

// startConverter queues every work in the library, which also resumes interrupted conversions.
// The returned function stops the worker and waits for it.
func (a *App) startConverter() (stop func()) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		log.Println("WARNING: ffmpeg が見つからないため、WAVのFLAC変換は無効です")
		return func() {}
	}
	a.conv.ffmpeg = bin
	a.conv.wake = make(chan struct{}, 1)
	rows, err := a.db.Query("SELECT id FROM works ORDER BY id")
	if err != nil {
		log.Printf("convert: %v", err)
	} else {
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			a.enqueueConvert(id)
		}
		rows.Close()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.convertLoop(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// enqueueConvert schedules a work for conversion without blocking.
func (a *App) enqueueConvert(id int64) {
	c := &a.conv
	if c.wake == nil {
		return
	}
	c.mu.Lock()
	c.queue = append(c.queue, id)
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (a *App) convertLoop(ctx context.Context) {
	c := &a.conv
	for {
		c.mu.Lock()
		var id int64
		if len(c.queue) > 0 {
			id, c.queue = c.queue[0], c.queue[1:]
		}
		c.mu.Unlock()
		if id != 0 {
			a.convertWork(ctx, id)
			if ctx.Err() != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		}
	}
}

// convertWork converts the WAV files of one work. Files that fail are left as they are.
func (a *App) convertWork(ctx context.Context, id int64) {
	if err := a.resumeConversions(id); err != nil {
		log.Printf("convert w%d: resume: %v", id, err)
		return
	}
	work, err := a.getWork(id)
	if err != nil {
		return // deleted while queued
	}
	if a.conv.mode == "off" {
		return
	}
	files := a.workFiles(id)
	if isSoftware(work, files) {
		return
	}
	taken := map[string]bool{}
	for _, f := range files {
		taken[strings.ToLower(f.Path)] = true
	}
	for _, f := range files {
		ext := filepath.Ext(f.Path)
		if !strings.EqualFold(ext, ".wav") {
			continue
		}
		dst := strings.TrimSuffix(f.Path, ext) + ".flac"
		if taken[strings.ToLower(dst)] {
			continue
		}
		err := a.convertFile(ctx, id, f.Path, dst)
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			taken[strings.ToLower(dst)] = true
			log.Printf("converted w%d/%s", id, dst)
		case !errors.Is(err, errNotConvertible) && !errors.Is(err, os.ErrNotExist):
			log.Printf("convert w%d/%s: %v", id, f.Path, err)
		}
	}
}

// isSoftware reports whether a work is a program, which loads its WAV files by name.
func isSoftware(w Work, files []fileEntry) bool {
	if w.WorkType != nil && (*w.WorkType == "game" || *w.WorkType == "tool") {
		return true
	}
	return slices.ContainsFunc(files, func(f fileEntry) bool {
		return strings.EqualFold(filepath.Ext(f.Path), ".exe")
	})
}

// convertFile converts src to dst (paths relative to the work) and replaces src once dst is verified.
func (a *App) convertFile(ctx context.Context, id int64, src, dst string) error {
	base := filepath.Join(a.lib, "w"+itoa(id))
	from, to := filepath.Join(base, filepath.FromSlash(src)), filepath.Join(base, filepath.FromSlash(dst))
	pcm, err := readWAVFormat(from)
	if err != nil {
		return err
	}
	if pcm.isFloat() && a.conv.mode == "int" {
		return errNotConvertible
	}
	dir, err := os.MkdirTemp(a.tmp, "convert-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "out.flac")
	// Naming the input codec keeps ffmpeg from guessing another one from the samples.
	in := []string{"-f", "wav", "-c:a", pcm.codec, "-i", from}
	out := []string{"-map", "0:a:0", "-c:a", "flac"}
	if pcm.reduced() {
		out = append(out, "-sample_fmt", "s32", "-bits_per_raw_sample", "24")
	}
	if _, err := a.ffmpeg(ctx, slices.Concat(in, out, []string{"-f", "flac", tmp})...); err != nil {
		return err
	}
	if err := a.verifyFLAC(ctx, in, pcm, tmp); err != nil {
		return err
	}
	if err := syncPath(tmp); err != nil {
		return err
	}
	return a.replaceWithFLAC(id, src, dst, tmp, to)
}

// verifyFLAC checks that the file holds every sample of the WAV and decodes to the same PCM.
func (a *App) verifyFLAC(ctx context.Context, wavInput []string, pcm wavFormat, flac string) error {
	f, err := os.Open(flac)
	if err != nil {
		return err
	}
	defer f.Close()
	// Equal hashes alone would miss samples that ffmpeg skipped in both files.
	if _, n, err := flacStreamInfo(f); err != nil || n == 0 || n != uint64(pcm.samples) {
		return fmt.Errorf("verify: %d samples, want %d (%v)", n, pcm.samples, err)
	}
	// 32-bit input is compared after the same reduction to 24 bits as the encode.
	codec := "pcm_s32le"
	if pcm.reduced() {
		codec = "pcm_s24le"
	}
	hash := func(input ...string) (string, error) {
		return a.ffmpeg(ctx, append(input, "-map", "0:a:0", "-c:a", codec, "-f", "md5", "pipe:1")...)
	}
	want, err := hash(slices.Clone(wavInput)...)
	if err != nil {
		return err
	}
	got, err := hash("-i", flac)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(want, "MD5=") || got != want {
		return fmt.Errorf("verify: hash mismatch: %q != %q", got, want)
	}
	return nil
}

func (a *App) ffmpeg(ctx context.Context, args ...string) (string, error) {
	args = append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "1"}, args...)
	cmd := exec.CommandContext(ctx, a.conv.ffmpeg, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// replaceWithFLAC moves a verified file into the library. The conversions row marks the FLAC as ours,
// so an interruption before finishConversion is completed later instead of looking like a shipped .flac.
func (a *App) replaceWithFLAC(id int64, src, dst, tmp, to string) error {
	a.conv.files.Lock()
	defer a.conv.files.Unlock()
	if _, err := os.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s already exists (%v)", dst, err)
	}
	if _, err := a.db.Exec("INSERT OR REPLACE INTO conversions (work_id, src, dst) VALUES (?,?,?)", id, src, dst); err != nil {
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		a.db.Exec("DELETE FROM conversions WHERE work_id=? AND src=?", id, src)
		return err
	}
	return a.finishConversion(id, src, dst)
}

// finishConversion removes the WAV and points the database at the FLAC. It can be repeated safely.
func (a *App) finishConversion(id int64, src, dst string) error {
	base := filepath.Join(a.lib, "w"+itoa(id))
	from, to := filepath.Join(base, filepath.FromSlash(src)), filepath.Join(base, filepath.FromSlash(dst))
	if err := syncPath(filepath.Dir(to)); err != nil {
		return err
	}
	if err := os.Remove(from); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var size int64
	for _, f := range a.workFiles(id) {
		size += f.Size
	}
	return a.inTx(func(tx *sql.Tx) error {
		// Insert and delete rather than update, so that the triggers leave a tombstone for the old path.
		if _, err := tx.Exec(`INSERT INTO progress (work_id, path, position, duration, updated_at)
			SELECT work_id, ?, position, duration, updated_at FROM progress WHERE work_id=? AND path=?
			ON CONFLICT(work_id, path) DO UPDATE SET position=excluded.position,
			duration=excluded.duration, updated_at=excluded.updated_at
			WHERE excluded.updated_at > progress.updated_at`, dst, id, src); err != nil {
			return err
		}
		for _, q := range []string{
			"DELETE FROM progress WHERE work_id=? AND path=?",
			"DELETE FROM track_meta WHERE work_id=? AND path=?",
			"DELETE FROM conversions WHERE work_id=? AND src=?",
		} {
			if _, err := tx.Exec(q, id, src); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE works SET size=? WHERE id=?", size, id)
		return err
	})
}

// resumeConversions completes replacements that were interrupted after the FLAC was verified.
func (a *App) resumeConversions(id int64) error {
	rows, err := a.db.Query("SELECT src, dst FROM conversions WHERE work_id=?", id)
	if err != nil {
		return err
	}
	var pending [][2]string
	for rows.Next() {
		var p [2]string
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	a.conv.files.Lock()
	defer a.conv.files.Unlock()
	for _, p := range pending {
		_, err := os.Lstat(filepath.Join(a.lib, "w"+itoa(id), filepath.FromSlash(p[1])))
		switch {
		case err == nil:
			err = a.finishConversion(id, p[0], p[1])
		case errors.Is(err, os.ErrNotExist): // interrupted before the move; convert it again
			_, err = a.db.Exec("DELETE FROM conversions WHERE work_id=? AND src=?", id, p[0])
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// syncPath flushes a file or directory to disk.
func syncPath(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

type wavFormat struct {
	codec   string // ffmpeg decoder
	samples int64  // per channel
}

func (w wavFormat) isFloat() bool { return w.codec == "pcm_f32le" }

// reduced reports whether the samples lose precision when stored as 24-bit FLAC.
func (w wavFormat) reduced() bool { return w.isFloat() || w.codec == "pcm_s32le" }

// readWAVFormat returns errNotConvertible for 64-bit float samples,
// and for float samples that would clip as integers.
func readWAVFormat(path string) (wavFormat, error) {
	var none wavFormat
	f, err := os.Open(path)
	if err != nil {
		return none, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return none, err
	}
	// Sizes in the header are 32-bit, so larger files can't be described reliably.
	if !info.Mode().IsRegular() || info.Size() > math.MaxUint32 {
		return none, errNotConvertible
	}
	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil || string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return none, errNotConvertible
	}
	var codec string
	var blockAlign int64
	for pos := int64(12); ; {
		var ch [8]byte
		if _, err := io.ReadFull(f, ch[:]); err != nil {
			return none, errNotConvertible
		}
		pos += 8
		n := int64(binary.LittleEndian.Uint32(ch[4:8]))
		switch string(ch[0:4]) {
		case "fmt ":
			b := make([]byte, min(n, 40))
			if _, err := io.ReadFull(f, b); err != nil || n < 16 {
				return none, errNotConvertible
			}
			tag := binary.LittleEndian.Uint16(b[0:2])
			if tag == 0xFFFE && len(b) >= 26 { // WAVE_FORMAT_EXTENSIBLE: the real tag starts the sub-format GUID
				tag = binary.LittleEndian.Uint16(b[24:26])
			}
			channels, bits := int64(binary.LittleEndian.Uint16(b[2:4])), int64(binary.LittleEndian.Uint16(b[14:16]))
			blockAlign = int64(binary.LittleEndian.Uint16(b[12:14]))
			codec = map[int64]string{8: "pcm_u8", 16: "pcm_s16le", 24: "pcm_s24le", 32: "pcm_s32le"}[bits]
			if tag == 3 && bits == 32 {
				codec = "pcm_f32le"
			} else if tag != 1 {
				codec = ""
			}
			if codec == "" || channels == 0 || blockAlign != channels*bits/8 {
				return none, errNotConvertible
			}
		case "data":
			if codec == "" {
				return none, errNotConvertible
			}
			// Streamed files leave the size unset; fall back to the rest of the file.
			if n == 0 || pos+n > info.Size() {
				n = info.Size() - pos
			}
			if n < blockAlign {
				return none, errNotConvertible
			}
			pcm := wavFormat{codec, n / blockAlign}
			if pcm.isFloat() {
				if err := checkFullScale(io.LimitReader(f, pcm.samples*blockAlign)); err != nil {
					return none, err
				}
			}
			return pcm, nil
		}
		pos += n + n%2
		if _, err := f.Seek(pos, io.SeekStart); err != nil {
			return none, err
		}
	}
}

// checkFullScale returns errNotConvertible if a float sample is NaN or outside [-1, 1].
func checkFullScale(r io.Reader) error {
	buf := make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(r, buf)
		for i := 0; i+4 <= n; i += 4 {
			v := math.Float32frombits(binary.LittleEndian.Uint32(buf[i:]))
			if !(v >= -1 && v <= 1) {
				return errNotConvertible
			}
		}
		switch err {
		case nil:
		case io.EOF, io.ErrUnexpectedEOF:
			return nil
		default:
			return err
		}
	}
}

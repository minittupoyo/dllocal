package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func newConvertApp(t *testing.T) *App {
	t.Helper()
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found")
	}
	a := newTestApp(t)
	a.tmp = filepath.Join(a.data, "tmp")
	os.MkdirAll(a.tmp, 0o755)
	a.conv.ffmpeg = bin
	return a
}

// wavBytes builds a WAV of random samples. tag is 1 (PCM), 3 (float) or 0xFFFE (extensible, float if 32 bits).
func wavBytes(tag uint16, bits, channels, samples int) []byte {
	block := channels * bits / 8
	data := make([]byte, samples*block)
	rng := rand.New(rand.NewSource(1))
	rng.Read(data)
	sub := uint16(1)
	if tag == 3 || (tag == 0xFFFE && bits == 32) {
		sub = 3
		for i := 0; i < len(data); i += 4 {
			binary.LittleEndian.PutUint32(data[i:], math.Float32bits(rng.Float32()*2-1))
		}
	}
	var f bytes.Buffer
	for _, v := range []any{tag, uint16(channels), uint32(44100), uint32(44100 * block), uint16(block), uint16(bits)} {
		binary.Write(&f, binary.LittleEndian, v)
	}
	if tag == 0xFFFE {
		binary.Write(&f, binary.LittleEndian, []uint16{22, uint16(bits), 3, 0, sub})
		f.WriteString("\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71")
	}
	var b bytes.Buffer
	chunk := func(id string, p []byte) {
		b.WriteString(id)
		binary.Write(&b, binary.LittleEndian, uint32(len(p)))
		b.Write(p)
		if len(p)%2 == 1 {
			b.WriteByte(0)
		}
	}
	chunk("fmt ", f.Bytes())
	chunk("LIST", []byte("INFOxxx"))
	chunk("data", data)
	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(b.Len()+4))
	out.WriteString("WAVE")
	out.Write(b.Bytes())
	return out.Bytes()
}

func withLastSample(wav []byte, v float32) []byte {
	binary.LittleEndian.PutUint32(wav[len(wav)-4:], math.Float32bits(v))
	return wav
}

func putFile(t *testing.T, a *App, id int64, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(a.lib, "w"+itoa(id), rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func pathsOf(a *App, id int64) map[string]int64 {
	m := map[string]int64{}
	for _, f := range a.workFiles(id) {
		m[f.Path] = f.Size
	}
	return m
}

func has(m map[string]int64, p string) bool { _, ok := m[p]; return ok }

func TestConvertFormats(t *testing.T) {
	a := newConvertApp(t)
	id := addWork(t, a, "A", nil, nil)
	for name, wav := range map[string][]byte{
		"u8.wav":        wavBytes(1, 8, 1, 5001),
		"s16.WAV":       wavBytes(1, 16, 2, 5000),
		"dir/s24.wav":   wavBytes(1, 24, 2, 5000),
		"ext24.wav":     wavBytes(0xFFFE, 24, 2, 5000),
		"s32.wav":       wavBytes(1, 32, 2, 5000),
		"f32.wav":       wavBytes(3, 32, 2, 5000),
		"extf32.wav":    wavBytes(0xFFFE, 32, 2, 5000),
		"skip over.wav": withLastSample(wavBytes(3, 32, 2, 50000), 1.5),
		"skip nan.wav":  withLastSample(wavBytes(3, 32, 2, 5000), float32(math.NaN())),
		"skip junk.wav": []byte("not a wav"),
		"skip none.wav": wavBytes(1, 16, 2, 0),
		"skip both.wav": wavBytes(1, 16, 2, 5000),
		// The case of the shipped file must not matter.
		"skip both.FLAC": []byte("shipped"),
	} {
		putFile(t, a, id, name, wav)
	}
	a.convertWork(context.Background(), id)

	files := pathsOf(a, id)
	for _, p := range []string{"u8.flac", "s16.flac", "dir/s24.flac", "ext24.flac", "f32.flac", "extf32.flac", "s32.flac",
		"skip over.wav", "skip nan.wav",
		"skip junk.wav", "skip none.wav", "skip both.wav", "skip both.FLAC"} {
		if !has(files, p) {
			t.Errorf("missing %s", p)
		}
	}
	if len(files) != 13 {
		t.Errorf("files: %v", files)
	}
	var sum int64
	for _, n := range files {
		sum += n
	}
	if w, _ := a.getWork(id); w.Size != sum {
		t.Errorf("size %d, want %d", w.Size, sum)
	}
	if left, _ := os.ReadDir(a.tmp); len(left) != 0 {
		t.Errorf("tmp left: %v", left)
	}
	// The original samples must come back bit for bit.
	flac := filepath.Join(a.lib, "w"+itoa(id), "dir", "s24.flac")
	out, err := exec.Command(a.conv.ffmpeg, "-v", "error", "-i", flac, "-c:a", "pcm_s32le", "-f", "md5", "pipe:1").Output()
	putFile(t, a, id, "again.wav", wavBytes(1, 24, 2, 5000))
	want, err2 := exec.Command(a.conv.ffmpeg, "-v", "error", "-i", filepath.Join(a.lib, "w"+itoa(id), "again.wav"),
		"-c:a", "pcm_s32le", "-f", "md5", "pipe:1").Output()
	if err != nil || err2 != nil || len(out) == 0 || !bytes.Equal(out, want) {
		t.Errorf("24-bit samples changed: %s %s %v %v", out, want, err, err2)
	}
}

func TestConvertMode(t *testing.T) {
	a := newConvertApp(t)
	for mode, want := range map[string][]string{
		"int": {"i.flac", "f.wav"},
		"off": {"i.wav", "f.wav"},
	} {
		a.conv.mode = mode
		id := addWork(t, a, mode, nil, nil)
		putFile(t, a, id, "i.wav", wavBytes(1, 16, 2, 5000))
		putFile(t, a, id, "f.wav", wavBytes(3, 32, 2, 5000))
		a.convertWork(context.Background(), id)
		if f := pathsOf(a, id); len(f) != 2 || !has(f, want[0]) || !has(f, want[1]) {
			t.Errorf("%s: %v", mode, f)
		}
	}
	if got := convertMode("false"); got != "off" {
		t.Errorf("unknown value: %s", got)
	}
}

func TestConvertKeepsWAVWhenUnverified(t *testing.T) {
	a := newConvertApp(t)
	id := addWork(t, a, "A", nil, nil)
	putFile(t, a, id, "a.wav", wavBytes(1, 16, 2, 5000))
	real := a.conv.ffmpeg
	// Encodes only the start, or hashes the two inputs differently.
	for name, script := range map[string]string{
		"short":    `case "$*" in *out.flac) exec "` + real + `" -t 0.01 "$@";; *) exec "` + real + `" "$@";; esac`,
		"mismatch": `case "$*" in *md5*) echo "MD5=$$";; *) exec "` + real + `" "$@";; esac`,
		"failure":  `exit 1`,
	} {
		fake := filepath.Join(t.TempDir(), "ffmpeg")
		os.WriteFile(fake, []byte("#!/bin/sh\n"+script+"\n"), 0o755)
		a.conv.ffmpeg = fake
		a.convertWork(context.Background(), id)
		if f := pathsOf(a, id); len(f) != 1 || !has(f, "a.wav") {
			t.Errorf("%s: %v", name, f)
		}
		if left, _ := os.ReadDir(a.tmp); len(left) != 0 {
			t.Errorf("%s: tmp left: %v", name, left)
		}
	}
}

func TestConvertSkipsSoftware(t *testing.T) {
	a := newConvertApp(t)
	game := addWork(t, a, "game", nil, nil)
	a.db.Exec("UPDATE works SET work_type='game' WHERE id=?", game)
	unknown := addWork(t, a, "no metadata", nil, nil)
	putFile(t, a, unknown, "bin/Game.EXE", []byte("MZ"))
	for _, id := range []int64{game, unknown} {
		putFile(t, a, id, "se/a.wav", wavBytes(1, 16, 2, 5000))
		a.convertWork(context.Background(), id)
		if !has(pathsOf(a, id), "se/a.wav") {
			t.Errorf("w%d was converted", id)
		}
	}
}

func TestConvertMovesProgress(t *testing.T) {
	syncMargin = 0
	a := newConvertApp(t)
	h, tok := a.routes(), login(t, a)
	id := addWork(t, a, "A", nil, nil)
	putFile(t, a, id, "a.wav", wavBytes(1, 16, 2, 5000))
	putFile(t, a, id, "a.wav.vtt", []byte("WEBVTT"))
	do(t, h, "PUT", "/api/works/"+itoa(id)+"/progress", tok,
		map[string]any{"path": "a.wav", "position": 42, "duration": 100, "updated_at": "2026-01-01T00:00:00Z"})
	do(t, h, "GET", "/api/works/"+itoa(id)+"/tracks", tok, nil) // fills track_meta
	time.Sleep(5 * time.Millisecond)
	since := time.Now().UTC().Format(tsLayout)
	time.Sleep(5 * time.Millisecond)
	a.convertWork(context.Background(), id)

	var s syncResponse
	json.Unmarshal(do(t, h, "GET", "/api/sync?since="+since, tok, nil).Body.Bytes(), &s)
	if len(s.Progress) != 1 || s.Progress[0].Path != "a.flac" || s.Progress[0].Position != 42 ||
		s.Progress[0].UpdatedAt != "2026-01-01T00:00:00.000Z" {
		t.Errorf("progress: %+v", s.Progress)
	}
	if len(s.Deleted.Progress) != 1 || s.Deleted.Progress[0] != (deletedProgress{id, "a.wav"}) {
		t.Errorf("tombstones: %+v", s.Deleted.Progress)
	}
	if len(s.Works) != 1 || s.Works[0].Size == 0 {
		t.Errorf("works: %+v", s.Works)
	}
	var tracks []track
	json.Unmarshal(do(t, h, "GET", "/api/works/"+itoa(id)+"/tracks", tok, nil).Body.Bytes(), &tracks)
	if len(tracks) != 1 || tracks[0].Path != "a.flac" || tracks[0].Duration == nil ||
		tracks[0].Subtitle == nil || tracks[0].Subtitle.Path != "a.wav.vtt" {
		t.Errorf("tracks: %+v", tracks)
	}
	var n int
	a.db.QueryRow("SELECT (SELECT COUNT(*) FROM track_meta WHERE path='a.wav') + (SELECT COUNT(*) FROM conversions)").Scan(&n)
	if n != 0 {
		t.Errorf("%d stale rows", n)
	}
}

// An interruption after the FLAC was moved must not leave both files behind.
func TestConvertResume(t *testing.T) {
	a := newConvertApp(t)
	placed := addWork(t, a, "moved", nil, nil)
	putFile(t, a, placed, "a.wav", wavBytes(1, 16, 2, 5000))
	putFile(t, a, placed, "a.flac", []byte("verified"))
	a.db.Exec("INSERT INTO progress (work_id, path, position, updated_at) VALUES (?,'a.wav',7,'2026-01-01')", placed)
	before := addWork(t, a, "not moved", nil, nil)
	putFile(t, a, before, "a.wav", wavBytes(1, 16, 2, 5000))
	for _, id := range []int64{placed, before} {
		a.db.Exec("INSERT INTO conversions (work_id, src, dst) VALUES (?,'a.wav','a.flac')", id)
	}
	stop := a.startConverter()
	defer stop()
	waitFor(t, func() bool { return !has(pathsOf(a, placed), "a.wav") && !has(pathsOf(a, before), "a.wav") })
	stop()
	if f := pathsOf(a, placed); len(f) != 1 || f["a.flac"] != int64(len("verified")) {
		t.Errorf("moved: %v", f)
	}
	if f := pathsOf(a, before); len(f) != 1 || !has(f, "a.flac") {
		t.Errorf("not moved: %v", f)
	}
	var pos float64
	a.db.QueryRow("SELECT position FROM progress WHERE work_id=? AND path='a.flac'", placed).Scan(&pos)
	if pos != 7 {
		t.Errorf("position %v", pos)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out")
		}
	}
}

func TestImportQueuesConversion(t *testing.T) {
	a := newConvertApp(t)
	stop := a.startConverter()
	defer stop()
	src := filepath.Join(t.TempDir(), "voice.zip")
	f, _ := os.Create(src)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("本編/01.wav")
	w.Write(wavBytes(1, 16, 2, 5000))
	zw.Close()
	f.Close()
	work, _, err := a.importArchive(src, "voice.zip", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		w, _ := a.getWork(work.ID)
		files := pathsOf(a, work.ID)
		return len(files) == 1 && has(files, "本編/01.flac") && w.Size == files["本編/01.flac"]
	})
}

func TestFindSubtitle(t *testing.T) {
	files := map[string]int64{"a.wav.vtt": 1, "b.WAV.srt": 1, "c.lrc": 1, "c.wav.vtt": 1, "d.mp3.VTT": 1}
	for audio, want := range map[string]string{
		"a.wav": "a.wav.vtt", "a.flac": "a.wav.vtt", "a.mp3": "", "b.WAV": "b.WAV.srt", "b.flac": "b.WAV.srt",
		"c.flac": "c.lrc", "d.mp3": "d.mp3.VTT", "e.wav": "",
	} {
		if got := findSubtitle(files, audio); got != want {
			t.Errorf("%s: %q, want %q", audio, got, want)
		}
	}
}

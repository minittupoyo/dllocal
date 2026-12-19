package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestAudioDuration(t *testing.T) {
	for _, name := range []string{"tone.wav", "tone.flac", "cbr.mp3", "vbr_xing.mp3", "vbr_noxing.mp3", "tone.m4a", "tone.aac", "tone.ogg", "tone.opus"} {
		d, err := audioDuration(filepath.Join("testdata", "audio", name))
		if err != nil || math.Abs(d-3) > 0.1 {
			t.Errorf("%s: %.3f %v", name, d, err)
		} else {
			t.Logf("%s: %.3f", name, d)
		}
	}
	if _, err := audioDuration(filepath.Join("testdata", "audio", "missing.mp3")); err == nil {
		t.Error("missing file should fail")
	}
}

func TestTrackDurations(t *testing.T) {
	a := newTestApp(t)
	h, tok := a.routes(), login(t, a)
	id := addWork(t, a, "A", nil, nil)
	dir := filepath.Join(a.lib, "w"+itoa(id))
	os.MkdirAll(dir, 0o755)
	wav, _ := os.ReadFile(filepath.Join("testdata", "audio", "tone.wav"))
	os.WriteFile(filepath.Join(dir, "01.wav"), wav, 0o644)
	os.WriteFile(filepath.Join(dir, "02.mp3"), []byte("not audio"), 0o644)

	get := func() map[string]*float64 {
		rec := do(t, h, "GET", "/api/works/"+itoa(id)+"/tracks", tok, nil)
		var tracks []track
		json.Unmarshal(rec.Body.Bytes(), &tracks)
		out := map[string]*float64{}
		for _, tr := range tracks {
			out[tr.Path] = tr.Duration
		}
		return out
	}
	d := get()
	if d["01.wav"] == nil || math.Abs(*d["01.wav"]-3) > 0.01 || d["02.mp3"] != nil {
		t.Fatalf("durations: %v", d)
	}
	var n int
	a.db.QueryRow("SELECT COUNT(*) FROM track_meta WHERE work_id=?", id).Scan(&n)
	if n != 2 {
		t.Errorf("cached rows: %d", n)
	}
	// A replaced file must be re-read rather than served from the cache.
	os.WriteFile(filepath.Join(dir, "01.wav"), makeWAV(1.5), 0o644)
	if d := get(); d["01.wav"] == nil || math.Abs(*d["01.wav"]-1.5) > 0.01 {
		t.Errorf("stale cache: %v", d["01.wav"])
	}
	do(t, h, "DELETE", "/api/works/"+itoa(id), tok, nil)
	a.db.QueryRow("SELECT COUNT(*) FROM track_meta").Scan(&n)
	if n != 0 {
		t.Errorf("track_meta left: %d", n)
	}
}

// makeWAV builds a silent 8kHz mono 16-bit WAV of the given length.
func makeWAV(seconds float64) []byte {
	n := uint32(seconds * 8000 * 2)
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, 8000)
	b = binary.LittleEndian.AppendUint32(b, 16000)
	b = append(b, 2, 0, 16, 0)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, n)
	b = append(b, make([]byte, n)...)
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	return b
}

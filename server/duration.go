package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var errUnknownDuration = errors.New("duration unknown")

// audioDuration reads the duration in seconds from the file's headers, scanning frames only when needed.
func audioDuration(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	var d float64
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		d, err = wavDuration(f, info.Size())
	case ".flac":
		d, err = flacDuration(f)
	case ".mp3":
		d, err = mp3Duration(f)
	case ".m4a", ".m4b", ".mp4":
		d, err = mp4Duration(f, info.Size())
	case ".ogg", ".opus", ".oga":
		d, err = oggDuration(f, info.Size())
	case ".aac":
		d, err = adtsDuration(f)
	default:
		return 0, errUnknownDuration
	}
	if err == nil && d <= 0 {
		err = errUnknownDuration
	}
	return d, err
}

func wavDuration(f io.ReadSeeker, size int64) (float64, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil || string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return 0, errUnknownDuration
	}
	var byteRate uint32
	pos := int64(12)
	for {
		var ch [8]byte
		if _, err := io.ReadFull(f, ch[:]); err != nil {
			return 0, errUnknownDuration
		}
		id, n := string(ch[0:4]), int64(binary.LittleEndian.Uint32(ch[4:8]))
		pos += 8
		switch id {
		case "fmt ":
			var fmtb [16]byte
			if n < 16 {
				return 0, errUnknownDuration
			}
			if _, err := io.ReadFull(f, fmtb[:]); err != nil {
				return 0, err
			}
			byteRate = binary.LittleEndian.Uint32(fmtb[8:12])
			if _, err := f.Seek(n-16+n%2, io.SeekCurrent); err != nil {
				return 0, err
			}
		case "data":
			if byteRate == 0 {
				return 0, errUnknownDuration
			}
			// Streamed/oversized files leave the size unset; fall back to the rest of the file.
			if n == 0 || n == 0xFFFFFFFF || pos+n > size {
				n = size - pos
			}
			return float64(n) / float64(byteRate), nil
		default:
			if _, err := f.Seek(n+n%2, io.SeekCurrent); err != nil {
				return 0, err
			}
		}
		pos += n + n%2
	}
}

// skipID3v2 positions f after a leading ID3v2 tag, if any.
func skipID3v2(f io.ReadSeeker) (int64, error) {
	var h [10]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return 0, err
	}
	if string(h[0:3]) != "ID3" {
		return f.Seek(0, io.SeekStart)
	}
	n := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
	n += 10
	if h[5]&0x10 != 0 {
		n += 10
	}
	return f.Seek(n, io.SeekStart)
}

func flacDuration(f io.ReadSeeker) (float64, error) {
	rate, samples, err := flacStreamInfo(f)
	if err != nil {
		return 0, err
	}
	return float64(samples) / float64(rate), nil
}

// flacStreamInfo returns the sample rate and the number of samples per channel.
func flacStreamInfo(f io.ReadSeeker) (rate uint32, samples uint64, err error) {
	if _, err := skipID3v2(f); err != nil {
		return 0, 0, err
	}
	var h [4 + 4 + 18]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[0:4]) != "fLaC" || h[4]&0x7f != 0 {
		return 0, 0, errUnknownDuration
	}
	si := h[8:]
	rate = uint32(si[10])<<12 | uint32(si[11])<<4 | uint32(si[12])>>4
	samples = uint64(si[13]&0x0f)<<32 | uint64(binary.BigEndian.Uint32(si[14:18]))
	if rate == 0 {
		return 0, 0, errUnknownDuration
	}
	return rate, samples, nil
}

type mpegFrame struct {
	size, samples, rate int
	mpeg1, mono         bool
}

var (
	mp3Bitrates = [2][3][16]int{ // [mpeg1?][layer-1][index] kbps
		{{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256}, {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}, {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}},
		{{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}, {0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384}, {0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}},
	}
	mp3Rates = [3]int{44100, 48000, 32000}
)

func parseMPEGFrame(h []byte) (mpegFrame, bool) {
	if h[0] != 0xFF || h[1]&0xE0 != 0xE0 {
		return mpegFrame{}, false
	}
	ver, layer := (h[1]>>3)&3, 4-int((h[1]>>1)&3) // ver: 0=2.5, 2=2, 3=1
	bi, ri, pad := int(h[2]>>4), int((h[2]>>2)&3), int((h[2]>>1)&1)
	if ver == 1 || layer == 4 || bi == 0 || bi == 15 || ri == 3 {
		return mpegFrame{}, false
	}
	m1 := ver == 3
	rate := mp3Rates[ri]
	if ver == 2 {
		rate /= 2
	} else if ver == 0 {
		rate /= 4
	}
	v := 0
	if m1 {
		v = 1
	}
	br := mp3Bitrates[v][layer-1][bi] * 1000
	fr := mpegFrame{rate: rate, mpeg1: m1, mono: h[3]>>6 == 3}
	switch {
	case layer == 1:
		fr.samples, fr.size = 384, (12*br/rate+pad)*4
	case layer == 3 && !m1:
		fr.samples, fr.size = 576, 72*br/rate+pad
	default:
		fr.samples, fr.size = 1152, 144*br/rate+pad
	}
	return fr, fr.size > 4
}

func mp3Duration(f io.ReadSeeker) (float64, error) {
	if _, err := skipID3v2(f); err != nil {
		return 0, err
	}
	r := bufio.NewReaderSize(f, 64<<10)
	// Find the first frame; some files have junk between the tag and the audio.
	var first mpegFrame
	skipped := 0
	for {
		h, err := r.Peek(4)
		if err != nil {
			return 0, errUnknownDuration
		}
		if fr, ok := parseMPEGFrame(h); ok {
			first = fr
			break
		}
		r.Discard(1)
		if skipped++; skipped > 1<<20 {
			return 0, errUnknownDuration
		}
	}
	// Xing/Info or VBRI headers carry the frame count, so no scan is needed.
	if buf, err := r.Peek(min(first.size, 200)); err == nil {
		side := 17
		switch {
		case first.mpeg1 && !first.mono:
			side = 32
		case !first.mpeg1 && first.mono:
			side = 9
		}
		if o := 4 + side; len(buf) >= o+12 {
			if tag := string(buf[o : o+4]); (tag == "Xing" || tag == "Info") && buf[o+7]&1 != 0 {
				frames := binary.BigEndian.Uint32(buf[o+8 : o+12])
				return float64(frames) * float64(first.samples) / float64(first.rate), nil
			}
		}
		if len(buf) >= 36+18 && string(buf[36:40]) == "VBRI" {
			frames := binary.BigEndian.Uint32(buf[50:54])
			return float64(frames) * float64(first.samples) / float64(first.rate), nil
		}
	}
	var samples int64
	var rate int
	for {
		h, err := r.Peek(4)
		if err != nil {
			break
		}
		fr, ok := parseMPEGFrame(h)
		if !ok {
			// Lost sync: trailing tags (ID3v1/APE) or garbage; resync byte by byte.
			if bytes.HasPrefix(h, []byte("TAG")) || bytes.HasPrefix(h, []byte("APET")) {
				break
			}
			if _, err := r.Discard(1); err != nil {
				break
			}
			continue
		}
		samples += int64(fr.samples)
		rate = fr.rate
		if _, err := r.Discard(fr.size); err != nil {
			break
		}
	}
	if rate == 0 {
		return 0, errUnknownDuration
	}
	return float64(samples) / float64(rate), nil
}

func adtsDuration(f io.ReadSeeker) (float64, error) {
	if _, err := skipID3v2(f); err != nil {
		return 0, err
	}
	rates := [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}
	r := bufio.NewReaderSize(f, 64<<10)
	var samples int64
	rate := 0
	for {
		h, err := r.Peek(7)
		if err != nil {
			break
		}
		if h[0] != 0xFF || h[1]&0xF6 != 0xF0 {
			if _, err := r.Discard(1); err != nil {
				break
			}
			continue
		}
		ri := int(h[2]>>2) & 0xF
		n := int(h[3]&3)<<11 | int(h[4])<<3 | int(h[5]>>5)
		if ri >= len(rates) || n < 7 {
			r.Discard(1)
			continue
		}
		rate = rates[ri]
		samples += int64(int(h[6]&3)+1) * 1024
		if _, err := r.Discard(n); err != nil {
			break
		}
	}
	if rate == 0 {
		return 0, errUnknownDuration
	}
	return float64(samples) / float64(rate), nil
}

// mp4Duration reads moov/mvhd; moov may sit after a large mdat, so boxes are skipped by seeking.
func mp4Duration(f io.ReadSeeker, size int64) (float64, error) {
	find := func(name string, end int64) (int64, int64, error) {
		for {
			pos, _ := f.Seek(0, io.SeekCurrent)
			if pos+8 > end {
				return 0, 0, errUnknownDuration
			}
			var h [8]byte
			if _, err := io.ReadFull(f, h[:]); err != nil {
				return 0, 0, err
			}
			n, hdr := int64(binary.BigEndian.Uint32(h[0:4])), int64(8)
			switch n {
			case 1:
				var l [8]byte
				if _, err := io.ReadFull(f, l[:]); err != nil {
					return 0, 0, err
				}
				n, hdr = int64(binary.BigEndian.Uint64(l[:])), 16
			case 0:
				n = end - pos
			}
			if n < hdr {
				return 0, 0, errUnknownDuration
			}
			if string(h[4:8]) == name {
				return pos + hdr, pos + n, nil
			}
			if _, err := f.Seek(pos+n, io.SeekStart); err != nil {
				return 0, 0, err
			}
		}
	}
	_, moovEnd, err := find("moov", size)
	if err != nil {
		return 0, err
	}
	if _, _, err := find("mvhd", moovEnd); err != nil {
		return 0, err
	}
	var b [32]byte
	if _, err := io.ReadFull(f, b[:]); err != nil {
		return 0, err
	}
	var scale uint32
	var dur uint64
	if b[0] == 1 {
		scale, dur = binary.BigEndian.Uint32(b[20:24]), binary.BigEndian.Uint64(b[24:32])
	} else {
		scale, dur = binary.BigEndian.Uint32(b[12:16]), uint64(binary.BigEndian.Uint32(b[16:20]))
	}
	if scale == 0 {
		return 0, errUnknownDuration
	}
	return float64(dur) / float64(scale), nil
}

// oggDuration divides the last page's granule position by the stream's sample rate.
func oggDuration(f io.ReadSeeker, size int64) (float64, error) {
	var page [27 + 255]byte
	if _, err := io.ReadFull(f, page[:27]); err != nil || string(page[0:4]) != "OggS" {
		return 0, errUnknownDuration
	}
	serial := binary.LittleEndian.Uint32(page[14:18])
	segs := int(page[26])
	if _, err := io.ReadFull(f, page[27:27+segs]); err != nil {
		return 0, err
	}
	var head [19]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return 0, err
	}
	var rate, preskip float64
	switch {
	case string(head[0:8]) == "OpusHead":
		rate, preskip = 48000, float64(binary.LittleEndian.Uint16(head[10:12]))
	case string(head[0:7]) == "\x01vorbis":
		rate = float64(binary.LittleEndian.Uint32(head[12:16]))
	default:
		return 0, errUnknownDuration
	}
	if rate == 0 {
		return 0, errUnknownDuration
	}
	tail := min(size, 256<<10)
	if _, err := f.Seek(size-tail, io.SeekStart); err != nil {
		return 0, err
	}
	buf := make([]byte, tail)
	if _, err := io.ReadFull(f, buf); err != nil {
		return 0, err
	}
	for i := bytes.LastIndex(buf, []byte("OggS")); i >= 0; i = bytes.LastIndex(buf[:i], []byte("OggS")) {
		if i+27 > len(buf) || binary.LittleEndian.Uint32(buf[i+14:i+18]) != serial {
			continue
		}
		granule := int64(binary.LittleEndian.Uint64(buf[i+6 : i+14]))
		if granule <= 0 {
			continue
		}
		return (float64(granule) - preskip) / rate, nil
	}
	return 0, errUnknownDuration
}

// durations returns each audio file's duration, using track_meta while size and mtime are unchanged.
// Files whose duration can't be read map to nil.
func (a *App) durations(workID int64, files []fileEntry) map[string]*float64 {
	type meta struct {
		size, mtime int64
		dur         *float64
	}
	cached := map[string]meta{}
	if rows, err := a.db.Query("SELECT path, size, mtime, duration FROM track_meta WHERE work_id=?", workID); err == nil {
		for rows.Next() {
			var p string
			var m meta
			rows.Scan(&p, &m.size, &m.mtime, &m.dur)
			cached[p] = m
		}
		rows.Close()
	}
	base := filepath.Join(a.lib, "w"+itoa(workID))
	out := map[string]*float64{}
	for _, f := range files {
		if !audioExts[strings.ToLower(filepath.Ext(f.Path))] {
			continue
		}
		full := filepath.Join(base, filepath.FromSlash(f.Path))
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		mtime := info.ModTime().UnixNano()
		if m, ok := cached[f.Path]; ok && m.size == info.Size() && m.mtime == mtime {
			out[f.Path] = m.dur
			continue
		}
		var dur *float64
		if d, err := audioDuration(full); err == nil {
			dur = &d
		}
		a.db.Exec(`INSERT INTO track_meta (work_id, path, size, mtime, duration) VALUES (?,?,?,?,?)
			ON CONFLICT(work_id, path) DO UPDATE SET size=excluded.size, mtime=excluded.mtime, duration=excluded.duration`,
			workID, f.Path, info.Size(), mtime, dur)
		out[f.Path] = dur
	}
	return out
}

// backfillDurations fills track_meta for works imported before durations were recorded.
func (a *App) backfillDurations() {
	rows, err := a.db.Query("SELECT id FROM works WHERE id NOT IN (SELECT DISTINCT work_id FROM track_meta)")
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		a.durations(id, a.workFiles(id))
	}
}

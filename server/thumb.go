package main

import (
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/image/draw"
)

var thumbWidths = []int{160, 320, 640}

func (a *App) thumbDir() string { return filepath.Join(a.data, "cache", "thumbs") }

// coverH serves the cover resized to the nearest allowed width, cached on disk.
func (a *App) coverH(w http.ResponseWriter, r *http.Request, work Work) {
	src := filepath.Join(a.lib, "w"+itoa(work.ID), ".cover.jpg")
	srcInfo, err := os.Stat(src)
	if work.Cover == nil || err != nil {
		fail(w, http.StatusNotFound, "Not Found")
		return
	}
	want, _ := strconv.Atoi(r.URL.Query().Get("w"))
	width := thumbWidths[len(thumbWidths)-1]
	for _, tw := range thumbWidths {
		if want <= tw {
			width = tw
			break
		}
	}
	dst := filepath.Join(a.thumbDir(), itoa(work.ID)+"_"+strconv.Itoa(width)+".jpg")
	if info, err := os.Stat(dst); err != nil || info.ModTime().Before(srcInfo.ModTime()) {
		if err := makeThumb(src, dst, width); err != nil {
			http.ServeFile(w, r, src)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, dst)
}

func makeThumb(src, dst string, width int) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	b := img.Bounds()
	if b.Dx() > width {
		out := image.NewRGBA(image.Rect(0, 0, width, b.Dy()*width/b.Dx()))
		draw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Src, nil)
		img = out
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".thumb-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := jpeg.Encode(tmp, img, &jpeg.Options{Quality: 82}); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	return os.Rename(tmp.Name(), dst)
}

func (a *App) removeThumbs(id int64) {
	files, _ := filepath.Glob(filepath.Join(a.thumbDir(), itoa(id)+"_*.jpg"))
	for _, f := range files {
		os.Remove(f)
	}
}

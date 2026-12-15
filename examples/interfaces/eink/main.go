// Command eink is Boldly on an e-ink panel: black and white, 296x128 like a common 2.9"
// panel, no touch, and slow to redraw (it flashes), so it's for glancing at, not using.
//
// It draws one read's rows as a 1-bit PNG, with anything that needs you inverted so you
// see it from the door, and it only redraws when what it shows has changed. The time at
// the top is when that was, so you know how fresh it is. Point your panel's driver at the
// PNG; on a desk, just open it.
//
//	boldly -plugins examples/plugins -routines examples/routines serve &
//	go run ./examples/interfaces/eink -look plant.list -out panel.png -every 1m
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/view"
)

const w, h = 296, 128

var ink = color.Palette{color.White, color.Black}

func main() {
	url := flag.String("url", "http://127.0.0.1:8787", "where boldly serve answers")
	look := flag.String("look", "plant.list", "the read it shows")
	out := flag.String("out", "panel.png", "the PNG to write")
	every := flag.Duration("every", 0, "look again this often, redrawing only on a change (0: once)")
	flag.Parse()
	c := boldly.Client{URL: *url}
	last := ""
	for {
		v, err := c.Look(*look, nil)
		if err != nil {
			log.Print(err)
		} else if k := key(v); k != last {
			last = k
			if err := write(*out, Draw(v, time.Now())); err != nil {
				log.Fatal(err)
			}
			log.Printf("redrew %s", *out)
		}
		if *every == 0 {
			return
		}
		time.Sleep(*every)
	}
}

// key is what the panel shows, so it can tell when that has changed.
func key(v view.View) string {
	var b strings.Builder
	for _, it := range items(v) {
		fmt.Fprintf(&b, "%s|%s|%s\n", it.Label, it.Value, it.State)
	}
	return v.Heading + "\n" + b.String()
}

// Draw is the panel: the heading big, the time it was drawn, a row per item, and what
// needs you inverted.
func Draw(v view.View, at time.Time) *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, w, h), ink)
	big(img, 6, 4, v.Heading)
	text(img, w-6-width(at.Format("15:04")), 18, at.Format("15:04"), 1)
	line(img, 30)
	worry := 0
	y := 34
	for _, it := range items(v) {
		if y+18 > h-16 {
			break
		}
		fg := uint8(1)
		if it.State == "warn" || it.State == "crit" {
			worry++
			fill(img, image.Rect(0, y, w, y+18), 1)
			fg = 0
		}
		text(img, 6, y+13, it.Label, fg)
		text(img, w-6-width(it.Value), y+13, it.Value, fg)
		y += 20
	}
	foot := "all fine"
	if worry > 0 {
		foot = fmt.Sprintf("%d need%s you", worry, map[bool]string{true: "s", false: ""}[worry == 1])
	}
	line(img, h-16)
	text(img, 6, h-4, foot, 1)
	return img
}

var face = basicfont.Face7x13

func width(s string) int { return font.MeasureString(face, s).Ceil() }

func text(img *image.Paletted, x, y int, s string, c uint8) {
	d := font.Drawer{Dst: img, Src: image.NewUniform(ink[c]), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

// big is text at twice the size, for the heading.
func big(img *image.Paletted, x, y int, s string) {
	small := image.NewPaletted(image.Rect(0, 0, width(s), 13), ink)
	text(small, 0, 10, s, 1)
	r := image.Rect(x, y, x+2*small.Bounds().Dx(), y+26)
	xdraw.NearestNeighbor.Scale(img, r, small, small.Bounds(), xdraw.Over, nil)
}

func fill(img *image.Paletted, r image.Rectangle, c uint8) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetColorIndex(x, y, c)
		}
	}
}

func line(img *image.Paletted, y int) { fill(img, image.Rect(6, y, w-6, y+1), 1) }

func write(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func items(v view.View) []view.Item {
	if v.List == nil {
		return nil
	}
	return v.List.Items
}

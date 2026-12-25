// Command textures bakes the reader's two textures into
// cmd/tenar/statisk: walnut.jpg, the one wood, and fibre.png, the grain
// in the paper and the wool. Run it from the root of the repository:
//
//	go run ./cmd/textures
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

func main() {
	dir := "cmd/tenar/statisk"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	var b bytes.Buffer
	check(jpeg.Encode(&b, walnut(), &jpeg.Options{Quality: 78}))
	check(os.WriteFile(filepath.Join(dir, "walnut.jpg"), b.Bytes(), 0o644))
	b.Reset()
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	check(enc.Encode(&b, fibre()))
	check(os.WriteFile(filepath.Join(dir, "fibre.png"), b.Bytes(), 0o644))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// walnut is planks of the log, the grain lying down. All edges meet
// their opposite: along the grain the noise itself repeats, and across
// it each plank fades into the next, the last into the first.
func walnut() image.Image {
	w := int(math.Round(logLength * perUnit))
	h := int(math.Round(plankHeight * perUnit))
	im := image.NewRGBA(image.Rect(0, 0, w, h*len(planks)))
	rows(h*len(planks), func(y int) {
		here := planks[y/h]
		next := planks[(y/h+1)%len(planks)]
		v := float64(y%h) / float64(h)
		for x := range w {
			z := (float64(x) + 0.5) * logLength / float64(w)
			at := func(p plank, v float64) vec3 {
				return wood(vec3{p.depth,
					p.top + v*plankHeight, z})
			}
			c := mix(at(here, v), at(next, v-1),
				smoothstep(1-fade, 1, v))
			im.Set(x, y, color.RGBA{byte8(c[0]), byte8(c[1]),
				byte8(c[2]), 255})
		}
	})
	return im
}

// fibre is brown dust of eight strengths, clear between the grains.
func fibre() image.Image {
	const size = 256
	p := make(color.Palette, 8)
	for i := range p {
		p[i] = color.NRGBA{92, 66, 34, uint8(i * 5 / 2)}
	}
	im := image.NewPaletted(image.Rect(0, 0, size, size), p)
	rows(size, func(y int) {
		for x := range size {
			n := 0.0
			for _, c := range []float64{64, 96, 128} {
				n += n1(vec3{float64(x) * c / size,
					float64(y) * c * 1.25 / size, c},
					vec3{c, c * 1.25, 1e6}) / 3
			}
			im.SetColorIndex(x, y, uint8(clamp((n-0.42)*18, 0, 7)))
		}
	})
	return im
}

// rows runs f for each row, on every processor.
func rows(n int, f func(int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := range next {
				f(y)
			}
		}()
	}
	for y := range n {
		next <- y
	}
	close(next)
	wg.Wait()
}

func byte8(v float64) uint8 { return uint8(clamp(v, 0, 1)*255 + 0.5) }

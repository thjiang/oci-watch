// Generate the pulse mark at native launcher resolutions.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func distance(x, y float64) float64 {
	line := [][2]float64{{16, 52}, {34, 52}, {43, 25}, {57, 75}, {66, 48}, {84, 48}}
	d := 100.
	for i, p := range line[1:] {
		a := line[i]
		u, v := p[0]-a[0], p[1]-a[1]
		t := min(1., max(0., ((x-a[0])*u+(y-a[1])*v)/(u*u+v*v)))
		d = min(d, math.Hypot(x-a[0]-t*u, y-a[1]-t*v))
	}
	return d
}

func render(n int) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	for j := range n {
		for i := range n {
			var alpha, white int
			for k := range 16 {
				x := (float64(i) + (float64(k%4)+.5)/4) * 100 / float64(n)
				y := (float64(j) + (float64(k/4)+.5)/4) * 100 / float64(n)
				dx, dy := math.Abs(x-50)/43, math.Abs(y-50)/43
				if dx*dx*dx*dx+dy*dy*dy*dy > 1 {
					continue
				}
				alpha++
				if math.Abs(y-50) < 31 && distance(x, y) < 3.3+22/float64(n) {
					white++
				}
			}
			if alpha > 0 {
				mix := func(v int) uint8 { return uint8(v + (255-v)*white/alpha) }
				im.SetNRGBA(i, j, color.NRGBA{mix(43), mix(86), mix(198), uint8(alpha * 255 / 16)})
			}
		}
	}
	return im
}
func main() {
	for _, n := range []int{16, 32, 64, 128, 256, 512, 1024} {
		im := render(n)
		for _, scale := range []int{1, 2} {
			size := n / scale
			if size == 64 || size < 16 || size > 512 {
				continue
			}
			suffix := ""
			if scale == 2 {
				suffix = "@2x"
			}
			f, err := os.Create(fmt.Sprintf("bin/Watch.iconset/icon_%dx%d%s.png", size, size, suffix))
			if err != nil {
				panic(err)
			}
			if err = png.Encode(f, im); err != nil {
				panic(err)
			}
			if err = f.Close(); err != nil {
				panic(err)
			}
		}
	}
}

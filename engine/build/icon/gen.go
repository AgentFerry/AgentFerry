//go:build ignore

// Icon generator. Everything agentferry shows is drawn from one mark: a
// swallow — migration between agents, a forked tail for routing, the return
// home to the local library — on a 44-unit grid. agentferry.svg is the
// drawing; agentferry-small.svg is the same bird with a shorter tail and no
// eye for the tray and the smallest tiles.
//
//	go run build/icon/gen.go tray internal/gui/tray.png     # 44px black template icon (macOS menu bar)
//	go run build/icon/gen.go tray-flap internal/gui/trayflap # its frames when clicked (a size after the folder for a bigger look)
//	go run build/icon/gen.go tray-linux internal/gui/traylinux # the Linux tray's mark, one PNG for each size a bar asks for
//	go run build/icon/gen.go app 64 internal/gui/icon.png   # app icon at a given size
//	go run build/icon/gen.go win 256 build/windows/icon-256.png # the Windows tile, filling its square
//	go run build/icon/gen.go web 180 internal/gui/assets/icons/apple-touch-icon.png # white ground, black mark, for the browser to tint
//	go run build/icon/gen.go win-ico internal/gui/icon-windows.ico # it at the tray's sizes, one .ico
//	go run build/icon/gen.go app-ico build/icon.ico         # the app's own .ico, to 256
//	go run build/icon/gen.go icns build/darwin/agentferry.icns # the macOS icon, from the same tiles
//	make icons                                              # regenerates all of them
package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

var (
	//go:embed agentferry.svg
	fullSVG string
	//go:embed agentferry-small.svg
	smallSVG string
)

// The tray's bird is agentferry-small.svg's: the still and the frames are
// the same short-tailed, eyeless drawing, so a click only moves it. Nothing
// is cut from the bird; #bird-body draws no part and #bird-wing is the small
// swallow.
const (
	markBody  = "M0 0L0 0L0 0Z"
	markArrow = "M40 18 C38 16 36 15 34 15 C31 15 29 16 27 18 L7 5 C12 13 18 19 24 22 C22 24 19 25 16 26 L6 21 C9 24 12 26 15 28 L7 35 C10 32 14 30 18 30 C22 29 26 28 29 27 C32 26 34 24 35 22 C37 21 39 19 40 18 Z"
)

func main() {
	var img image.Image
	switch {
	case len(os.Args) == 3 && os.Args[1] == "tray":
		img = tray()
	case len(os.Args) == 3 && os.Args[1] == "tray-flap":
		if err := trayFlap(os.Args[2], 44); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "tray-flap":
		n, _ := strconv.Atoi(os.Args[3])
		if err := trayFlap(os.Args[2], n); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "tray-linux":
		if err := trayLinux(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "glyph":
		n, _ := strconv.Atoi(os.Args[2])
		img = glyph(n)
	case len(os.Args) == 4 && (os.Args[1] == "app" || os.Args[1] == "app-dark"):
		n, _ := strconv.Atoi(os.Args[2])
		img = app(n, os.Args[1] == "app-dark")
	case len(os.Args) == 4 && os.Args[1] == "win":
		n, _ := strconv.Atoi(os.Args[2])
		img = win(n)
	case len(os.Args) == 4 && os.Args[1] == "web":
		n, _ := strconv.Atoi(os.Args[2])
		img = web(n, false)
	case len(os.Args) == 4 && os.Args[1] == "web-square":
		n, _ := strconv.Atoi(os.Args[2])
		img = web(n, true)
	case len(os.Args) == 3 && os.Args[1] == "win-ico":
		if err := winICO(os.Args[2], trayICOSizes); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "app-ico":
		if err := winICO(os.Args[2], appICOSizes); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "icns":
		if err := writeICNS(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	default:
		fmt.Fprintln(os.Stderr, "usage: gen.go tray <out.png> | gen.go app|app-dark|win|web|web-square|glyph <size> <out.png> | gen.go win-ico|app-ico <out.ico> | gen.go icns <out.icns>")
		os.Exit(2)
	}
	f, err := os.Create(os.Args[len(os.Args)-1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// trayK is the mark's size in the tray's 22pt square: as large as other
// apps' menu bar icons, whose glyphs fill 18pt of a 22pt bar, and clear of
// the sides so a frame that moves the bird can't touch them.
const trayK = 0.8

// tray draws the silhouette as a macOS template image (black + alpha),
// 22pt at 2x.
func tray() image.Image {
	const S = 44
	off := S / 2 * (1 - trayK)
	k := float64(S) * trayK / 44
	return black(coverage(parse(smallSVG), S, 8, k, off, off), S)
}

// black is a coverage grid as a black glyph on transparency.
func black(cov []float64, n int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, a := range cov {
		img.SetNRGBA(i%n, i/n, color.NRGBA{0, 0, 0, uint8(a*255 + 0.5)})
	}
	return img
}

// linuxTrayK is the mark's size in the Linux tray's square. A bar gives an
// icon its own padding, and at 16px every pixel counts, so it fills more of
// it than the Mac's (trayK).
const linuxTrayK = 0.9

// linuxTraySizes are the sizes of the Linux tray's mark: a
// StatusNotifierItem's IconPixmap holds them all, and the host takes the
// one it draws at: GNOME's AppIndicator 16px a scale (32 at 2x), XFCE's
// and KDE's panels their own size, 16 to 24 at 1x, waybar and Quickshell
// what the bar is set to. A size drawn for is sharp; a bar between them
// scales the next one down.
var linuxTraySizes = []int{16, 20, 22, 24, 32, 40, 44, 48, 64}

// trayLinux writes the Linux tray's mark at each of linuxTraySizes,
// bird-<n>.png, black on transparency: agentferry tints it to the bar.
func trayLinux(dir string) error {
	for _, n := range linuxTraySizes {
		k := float64(n) * linuxTrayK / 44
		off := float64(n) / 2 * (1 - linuxTrayK)
		f, err := os.Create(fmt.Sprintf("%s/bird-%d.png", dir, n))
		if err != nil {
			return err
		}
		err = png.Encode(f, black(coverage(parse(smallSVG), n, 8, k, off, off), n))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// The tray's flap is the header logo's (internal/gui/assets/app.css,
// .logo.wag): the bird glides forward and back over .9s,
// cubic-bezier(.3, 0, .3, 1) between each two keyframes. Keep the three
// alike (internal/gui/flapkeys.go has the same table).
const (
	flapSecs  = 0.9
	flapEvery = 0.03 // a frame every 30ms: internal/gui's flap plays them so
)

// A keyframe: at is the fraction of the animation, dx how far the bird
// has moved right, in the drawing's units.
type key struct{ at, dx float64 }

var glideKeys = []key{{0, 0}, {.18, 3}, {.42, 1}, {.62, 2.4}, {1, 0}}

// trayFlap writes the frames the tray icon plays when it is clicked,
// flap-01.png on, one every flapEvery of the animation, the still mark at
// both ends left out.
func trayFlap(dir string, S int) error {
	body, arrow := parse(`d="`+markBody+`"`), parse(`d="`+markArrow+`"`)
	const ss = 8
	k := float64(S) * trayK / 44
	off := float64(S) / 2 * (1 - trayK)
	n := int(math.Round(flapSecs / flapEvery))
	for f := 1; f < n; f++ {
		t := float64(f) / float64(n)
		dx := keyed(glideKeys, t)
		cov := coverage(body, S, ss, k, off, off)
		m := coverage(arrow, S, ss, k, off+dx*k, off)
		for i := range cov {
			cov[i] = 1 - (1-cov[i])*(1-m[i])
		}
		out, err := os.Create(fmt.Sprintf("%s/flap-%02d.png", dir, f))
		if err != nil {
			return err
		}
		err = png.Encode(out, black(cov, S))
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// keyed is the glide at t of keyframes played as CSS plays them, each step
// eased by cubic-bezier(.3, 0, .3, 1).
func keyed(ks []key, t float64) float64 {
	for i := 1; i < len(ks); i++ {
		if t <= ks[i].at {
			a, b := ks[i-1], ks[i]
			return a.dx + (b.dx-a.dx)*ease((t-a.at)/(b.at-a.at))
		}
	}
	return ks[len(ks)-1].dx
}

// ease is cubic-bezier(.3, 0, .3, 1): x found for the curve's parameter by
// bisection, and its y.
func ease(x float64) float64 {
	bez := func(u, p1, p2 float64) float64 { return 3*u*(1-u)*(1-u)*p1 + 3*u*u*(1-u)*p2 + u*u*u }
	lo, hi := 0.0, 1.0
	for range 40 {
		m := (lo + hi) / 2
		if bez(m, .3, .3) < x {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, 0, 1)
}

// glyph is the mark alone, black on clear, as big on an n-pixel canvas as
// app draws it on its tile: the layer of build/darwin/AppIcon.icon, which
// macOS 26 lays on a tile of its own, light or dark.
func glyph(n int) image.Image {
	S := float64(n)
	k := S * 0.8 / 44
	o := S/2 - 22*k
	return black(coverage(parse(fullSVG), n, 4, k, o, o), n)
}

// The tile's colours: light mint, shading down, with the bird in dark pine.
// The Dock's dark appearance swaps in deep teal with a mint bird.
var (
	tileTop, tileBottom = [3]float64{0xdd, 0xf7, 0xec}, [3]float64{0xbf, 0xe8, 0xdb}
	tileInk             = [3]float64{0x0b, 0x3b, 0x32}
	darkTop, darkBottom = [3]float64{0x14, 0x57, 0x4b}, [3]float64{0x0a, 0x34, 0x2d}
	darkInk             = [3]float64{0x5e, 0xea, 0xd4}
	/* the browser's icons are the light mint tile with the pine bird, so
	   webappmark.go can draw the bird in the reader's accent */
	paperTop, paperBottom = [3]float64{0xdd, 0xf7, 0xec}, [3]float64{0xbf, 0xe8, 0xdb}
	paperInk              = [3]float64{0x0b, 0x3b, 0x32}
)

// app draws a rounded square, light mint shading down, with the bird in dark
// pine, on macOS's icon grid: the tile is ~80% of the canvas, the rest left
// clear as the Dock and Finder expect.
func app(n int, dark bool) image.Image {
	S := float64(n)
	inset := S * 0.1
	top, bottom, ink := tileTop, tileBottom, tileInk
	if dark {
		// The Dock's dark appearance: deep teal with the bird in mint, the
		// same two colours the icon study kept for dark surfaces.
		top, bottom, ink = darkTop, darkBottom, darkInk
	}
	return tile(n, inset, (S-2*inset)*0.225, top, bottom, ink)
}

// win is the same tile as Windows draws an app's icon: filling its square,
// as the icons beside it in the taskbar, the tray and Start do. A pixel is
// left round it from 32px up, a 32nd of the side, so the rounded corners'
// soft edge stays inside the square; under 32px that pixel would be most
// of the margin and only blur the edge, so the tile meets it.
func win(n int) image.Image {
	inset := float64(n / 32)
	return tile(n, inset, (float64(n)-2*inset)*0.2, tileTop, tileBottom, tileInk)
}

// web is the favicon-grade icon: the bird in dark pine on the light mint
// tile, on macOS's grid (or filling its square), for webappmark.go to draw
// the bird in the reader's accent.
func web(n int, square bool) image.Image {
	S := float64(n)
	inset := S * 0.1
	radius := (S - 2*inset) * 0.225
	if square {
		inset, radius = 0, 0
	}
	return tile(n, inset, radius, paperTop, paperBottom, paperInk)
}

// tile draws the rounded square inset from each edge of an n-pixel canvas,
// its corners of the given radius, and the mark on it at .8 of its side.
func tile(n int, inset, radius float64, bg1, bg2, ink [3]float64) image.Image {
	S := float64(n)
	side := S - 2*inset
	k := side * 0.8 / 44
	o := inset + side/2 - 22*k
	ss := 4
	if n <= 64 {
		ss = 8
	}
	mark := coverage(parse(fullSVG), n, ss, k, o, o)
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var tile float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := float64(x) + (float64(sx)+0.5)/float64(ss)
					fy := float64(y) + (float64(sy)+0.5)/float64(ss)
					if roundRect(fx, fy, inset, inset, side, side, radius) {
						tile++
					}
				}
			}
			if tile == 0 {
				continue
			}
			t := float64(y) / S
			a := mark[y*n+x]
			r := (bg1[0]*(1-t)+bg2[0]*t)*(1-a) + ink[0]*a + 0.5
			g := (bg1[1]*(1-t)+bg2[1]*t)*(1-a) + ink[1]*a + 0.5
			b := (bg1[2]*(1-t)+bg2[2]*t)*(1-a) + ink[2]*a + 0.5
			img.SetNRGBA(x, y, color.NRGBA{uint8(r), uint8(g), uint8(b), uint8(tile / float64(ss*ss) * 255)})
		}
	}
	return img
}

// trayICOSizes are the sizes Windows asks a tray icon for (SM_CXSMICON):
// 16px at 100% scaling, 20, 24, 32 and 40 at 125% to 250%, and 48 and 64
// beyond. Wails picks the one it needs from the .ico, where a single PNG
// was scaled down by the system and blurred.
var trayICOSizes = []int{16, 20, 24, 32, 40, 48, 64}

// appICOSizes are the sizes the app's own .ico carries: what Explorer and
// the taskbar ask for, to 256.
var appICOSizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

// winICO writes win's tile at each size into one .ico, each image a PNG
// (Windows Vista on reads them).
func winICO(out string, sizes []int) error {
	var pngs [][]byte
	for _, n := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, win(n)); err != nil {
			return err
		}
		pngs = append(pngs, b.Bytes())
	}
	var ico bytes.Buffer
	le := binary.LittleEndian
	ico.Write(le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), uint16(len(sizes))))
	at := 6 + 16*len(sizes)
	for i, n := range sizes {
		d := byte(n)
		if n >= 256 {
			d = 0
		}
		e := []byte{d, d, 0, 0}
		e = le.AppendUint16(e, 1)  // planes
		e = le.AppendUint16(e, 32) // bits per pixel
		e = le.AppendUint32(e, uint32(len(pngs[i])))
		e = le.AppendUint32(e, uint32(at))
		ico.Write(e)
		at += len(pngs[i])
	}
	for _, p := range pngs {
		ico.Write(p)
	}
	return os.WriteFile(out, ico.Bytes(), 0o644)
}

// icnsICs are the PNG entries a modern .icns carries: 16, 32, 64, 128, 256,
// 512 and 1024 pixels, as 1x and 2x of the sizes macOS asks for.
var icnsICs = []struct {
	typ string
	n   int
}{
	{"ic11", 32}, {"ic12", 64}, {"ic07", 128}, {"ic13", 256},
	{"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024},
}

// writeICNS packs the app tiles into one .icns: a header, then each PNG in
// its own block (the format macOS has read since 10.7).
func writeICNS(out string) error {
	var body bytes.Buffer
	be := binary.BigEndian
	for _, e := range icnsICs {
		var p bytes.Buffer
		if err := png.Encode(&p, app(e.n, false)); err != nil {
			return err
		}
		body.WriteString(e.typ)
		body.Write(be.AppendUint32(nil, uint32(8+p.Len())))
		body.Write(p.Bytes())
	}
	var f bytes.Buffer
	f.WriteString("icns")
	f.Write(be.AppendUint32(nil, uint32(8+body.Len())))
	f.Write(body.Bytes())
	return os.WriteFile(out, f.Bytes(), 0o644)
}

// coverage rasterises a shape, scaled by k and moved to (ox, oy), onto an n×n
// grid of pixels with ss×ss samples each, and gives each pixel's coverage in
// 0..1. It fills even-odd, a scanline at a time.
func coverage(rings [][][2]float64, n, ss int, k, ox, oy float64) []float64 {
	cov := make([]float64, n*n)
	per := 1 / float64(ss*ss)
	var xs []float64
	for y := 0; y < n*ss; y++ {
		v := ((float64(y)+0.5)/float64(ss) - oy) / k
		xs = xs[:0]
		for _, r := range rings {
			for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
				a, b := r[j], r[i]
				if (a[1] > v) != (b[1] > v) {
					u := a[0] + (v-a[1])*(b[0]-a[0])/(b[1]-a[1])
					xs = append(xs, (u*k+ox)*float64(ss))
				}
			}
		}
		sort.Float64s(xs)
		row := cov[(y/ss)*n:][:n]
		for i := 0; i+1 < len(xs); i += 2 {
			// sample centres x+0.5 that fall between the two crossings
			lo := int(math.Max(0, math.Ceil(xs[i]-0.5)))
			hi := int(math.Min(float64(n*ss), math.Ceil(xs[i+1]-0.5)))
			for x := lo; x < hi; x++ {
				row[x/ss] += per
			}
		}
	}
	return cov
}

// parse reads the path out of one of the SVGs: absolute M, L, C and Z
// commands, each curve cut into short segments, one polygon per subpath.
func parse(svg string) [][][2]float64 {
	d := svg[strings.Index(svg, ` d="`)+4:]
	d = d[:strings.IndexByte(d, '"')]
	f := strings.Fields(strings.NewReplacer("M", " M ", "L", " L ", "C", " C ", "Z", " Z ").Replace(d))
	num := func(i int) float64 { x, _ := strconv.ParseFloat(f[i], 64); return x }
	var rings [][][2]float64
	var pts [][2]float64
	cmd := ""
	for i := 0; i < len(f); {
		if c := f[i]; c == "M" || c == "L" || c == "C" || c == "Z" {
			cmd = c
			i++
		}
		switch cmd {
		case "M", "L":
			if cmd == "M" && len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
			pts = append(pts, [2]float64{num(i), num(i + 1)})
			i += 2
			cmd = "L" // further pairs after M are lines
		case "C":
			p := pts[len(pts)-1]
			c := [8]float64{p[0], p[1], num(i), num(i + 1), num(i + 2), num(i + 3), num(i + 4), num(i + 5)}
			for s := 1; s <= 8; s++ {
				t := float64(s) / 8
				m := 1 - t
				pts = append(pts, [2]float64{
					m*m*m*c[0] + 3*m*m*t*c[2] + 3*m*t*t*c[4] + t*t*t*c[6],
					m*m*m*c[1] + 3*m*m*t*c[3] + 3*m*t*t*c[5] + t*t*t*c[7],
				})
			}
			i += 6
		case "Z":
			if len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
		}
	}
	if len(pts) > 0 {
		rings = append(rings, pts)
	}
	return rings
}

// roundRect is a rounded square: true inside it.
func roundRect(px, py, x, y, w, h, r float64) bool {
	if px < x || py < y || px > x+w || py > y+h {
		return false
	}
	cx := math.Max(x+r, math.Min(px, x+w-r))
	cy := math.Max(y+r, math.Min(py, y+h-r))
	return math.Hypot(px-cx, py-cy) <= r
}

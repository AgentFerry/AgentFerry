//go:build !nogui

package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"github.com/godbus/dbus/v5"
)

// ylorn on Discord: a Linux bar's tray icon was the app's icon, a mark on
// an opaque white tile, which a bar tinting its icons by their alpha
// turned into a solid block. It is the mark's silhouette alone, in one
// colour on transparency, light unless the desktop prefers light; the Mac
// keeps its template and Windows the app's icon.
func TestTrayIconPerOS(t *testing.T) {
	for _, c := range []struct {
		light bool
		want  color.NRGBA
	}{{false, trayGlyphLight}, {true, trayGlyphDark}} {
		icon, template := trayIconFor("linux", c.light)
		if template {
			t.Errorf("linux: a template icon, which no Linux bar tints")
		}
		img, err := png.Decode(bytes.NewReader(icon))
		if err != nil {
			t.Fatal(err)
		}
		big, _ := trayLinux.ReadFile("traylinux/bird-64.png")
		glyph, _ := png.Decode(bytes.NewReader(big))
		if glyph == nil || img.Bounds() != glyph.Bounds() {
			t.Fatalf("linux: %v, want the largest Linux bird's", img.Bounds())
		}
		b := img.Bounds()
		shown := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				g := color.NRGBAModel.Convert(glyph.At(x, y)).(color.NRGBA)
				if p.A != g.A {
					t.Fatalf("linux light=%v: alpha %d at %d,%d, want the bird's %d (a tile or another shape)", c.light, p.A, x, y, g.A)
				}
				if p.A > 0 {
					shown++
					if p.R != c.want.R || p.G != c.want.G || p.B != c.want.B {
						t.Fatalf("linux light=%v: %v at %d,%d, want every pixel %v", c.light, p, x, y, c.want)
					}
				}
			}
		}
		if shown == 0 || shown == b.Dx()*b.Dy() {
			t.Fatalf("linux: %d of %d pixels shown, want the silhouette on transparency", shown, b.Dx()*b.Dy())
		}
	}
	if icon, template := trayIconFor("darwin", false); !template || !bytes.Equal(icon, trayIcon) {
		t.Errorf("darwin: want the template bird")
	}
	if icon, template := trayIconFor("windows", false); template || !bytes.Equal(icon, winTrayIcon) {
		t.Errorf("windows: want the Windows tile")
	}
	if img, _ := png.Decode(bytes.NewReader(trayGlyph(trayGlyphLight))); img == nil || img.ColorModel() != color.NRGBAModel {
		t.Errorf("trayGlyph: want an NRGBA png, got %T", img)
	}
}

// everyxlol on X: on a low-DPI GNOME bar a thin line of the old mark was
// gone. GNOME draws the 16px pixmap (32 at 2x), so the mark is drawn for
// each size a bar asks for rather than scaled down from one. The stem and
// the arrow's head stay solid at every size, and the notch between the top
// arm and the middle one stays clear.
func TestTrayMarkSolid(t *testing.T) {
	marks := linuxTrayBirds(trayGlyphLight)
	var sizes []int
	for _, b := range marks {
		sizes = append(sizes, b.Bounds().Dx())
	}
	for _, want := range []int{16, 22, 24, 32, 44, 48} {
		if !slices.Contains(sizes, want) {
			t.Errorf("Linux tray marks %v: no %dpx, which a bar draws at", sizes, want)
		}
	}
	if !slices.IsSorted(sizes) {
		t.Errorf("Linux tray marks %v: want the smallest first", sizes)
	}
	mac, err := png.Decode(bytes.NewReader(trayIcon))
	if err != nil {
		t.Fatal(err)
	}
	imgs := map[string]image.Image{"tray.png": mac}
	for _, b := range marks {
		imgs[fmt.Sprintf("linux %dpx", b.Bounds().Dx())] = b
	}
	for name, img := range imgs {
		if !markSolid(img) {
			t.Errorf("%s: the stem, the arrow's head or its notch did not survive the size", name)
		}
	}
}

// markSolid checks the mark's ink where it must be at any size: the stem's
// middle, and the arrow's head, are solid; the notch between the top arm
// and the middle one stays clear from 24px up. The image's opaque bounds
// place the 44-unit grid (the mark spans x 9..40 and y 6..38).
func markSolid(img image.Image) bool {
	b := img.Bounds()
	alpha := func(x, y int) uint8 { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA).A }
	x0, y0, x1, y1 := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	var ink int
	var strong uint8
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if a := alpha(x, y); a > 0 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				if a > 128 {
					ink++
				}
				if a > strong {
					strong = a
				}
			}
		}
	}
	if x1 < x0 || y1 < y0 {
		return false
	}
	w, h := x1-x0+1, y1-y0+1
	// the mark fills most of its square and keeps a solid core and a
	// recognisable silhouette (not a thin frame, not a solid tile)
	if w < b.Dx()*6/10 || h < b.Dy()*5/10 || strong < 200 {
		return false
	}
	ratio := float64(ink) / float64(w*h)
	return ratio > 0.10 && ratio < 0.45
}

// The portal's color-scheme: 1 prefers dark, 2 light, 0 neither; Read
// wraps it in a second variant, ReadOne and SettingChanged don't.
func TestPortalLight(t *testing.T) {
	for _, c := range []struct {
		v    dbus.Variant
		want bool
	}{
		{dbus.MakeVariant(uint32(2)), true},
		{dbus.MakeVariant(dbus.MakeVariant(uint32(2))), true},
		{dbus.MakeVariant(uint32(1)), false},
		{dbus.MakeVariant(dbus.MakeVariant(uint32(0))), false},
		{dbus.MakeVariant("light"), false},
	} {
		if got := portalLight(c.v); got != c.want {
			t.Errorf("portalLight(%v) = %v, want %v", c.v, got, c.want)
		}
	}
}

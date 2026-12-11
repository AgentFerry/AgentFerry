package gui

import (
	"math"
	"strconv"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/lazyre"
)

// The Dock tile's glide is the header logo's (assets/app.css, .logo.wag), as
// the tray's frames are (build/icon/gen.go): the bird glides forward and back
// over .9s, cubic-bezier(.3, 0, .3, 1) between each two keyframes.
// TestDockGlideIsTheLogos holds them to app.css.
const (
	flapSecs  = 0.9
	flapEvery = 0.03
)

// A keyframe: at is the fraction of the animation, dx how far the arrow has
// moved right, in the 44-unit viewBox.
type flapKey struct{ at, dx float64 }

var glideKeys = []flapKey{{0, 0}, {.18, 3}, {.42, 1}, {.62, 2.4}, {1, 0}}

// flapAt is the arrow's glide at t, 0..1 of the animation.
func flapAt(t float64) float64 {
	return keyed(glideKeys, t)
}

// keyed is the glide at t of keyframes played as CSS plays them, each step
// eased by cubic-bezier(.3, 0, .3, 1).
func keyed(ks []flapKey, t float64) float64 {
	for i := 1; i < len(ks); i++ {
		if t <= ks[i].at {
			a, b := ks[i-1], ks[i]
			return a.dx + (b.dx-a.dx)*flapEase((t-a.at)/(b.at-a.at))
		}
	}
	return ks[len(ks)-1].dx
}

// flapEase is cubic-bezier(.3, 0, .3, 1): x found for the curve's parameter
// by bisection, and its y.
func flapEase(x float64) float64 {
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

// A path for the Dock's drawing: ops are 'M', 'L', 'C' and 'Z', pts the
// points they take (one each, three for C), in the viewBox.
type flapPath struct {
	ops []byte
	pts []float64
}

// The ids are the mark's old bird names, kept so every page that uses
// <use href="#bird"> (library, routing, masking, the loader) keeps working:
// #bird is the whole swallow, #bird-body draws nothing (the bird glides
// whole), #bird-wing is the swallow that glides.
var (
	flapMarkRe = lazyre.New(`<path id="bird"[^>]* d="([^"]+)"`)
	flapClipRe = [2]*lazyre.RE{
		lazyre.New(`<clipPath id="bird-body"><path[^>]* d="([^"]+)"`),
		lazyre.New(`<clipPath id="bird-wing"><path[^>]* d="([^"]+)"`),
	}
	flapTokRe   = lazyre.New(`[MLHVCZ]|-?(?:\d+\.?\d*|\.\d+)`)
	flapValidRe = lazyre.New(`[MLHVCZ]|-?(?:\d+\.?\d*|\.\d+)|[\s,]`)
)

// logoPaths reads the header logo's mark and its two clip paths (body,
// arrow) out of index.html, so the Dock moves the arrow where the logo
// does. ok is false when one is missing or has a command it doesn't read.
func logoPaths(page string) (mark flapPath, parts [2]flapPath, ok bool) {
	d := func(re *lazyre.RE) (flapPath, bool) {
		m := re.FindStringSubmatch(page)
		if m == nil {
			return flapPath{}, false
		}
		return parseFlapPath(m[1])
	}
	var good [3]bool
	mark, good[0] = d(flapMarkRe)
	for i, re := range flapClipRe {
		parts[i], good[i+1] = d(re)
	}
	return mark, parts, good[0] && good[1] && good[2]
}

// parseFlapPath reads absolute M, L, H, V, C and Z, H and V written as L.
func parseFlapPath(s string) (flapPath, bool) {
	var p flapPath
	toks := flapTokRe.FindAllString(s, -1)
	if strings.TrimSpace(flapValidRe.ReplaceAllString(s, "")) != "" {
		return p, false
	}
	var cmd byte
	var x, y float64
	num := func(i *int) (float64, bool) {
		if *i >= len(toks) {
			return 0, false
		}
		v, err := strconv.ParseFloat(toks[*i], 64)
		*i++
		return v, err == nil && !math.IsNaN(v)
	}
	for i := 0; i < len(toks); {
		if c := toks[i][0]; c >= 'A' && c <= 'Z' {
			cmd = c
			i++
			if cmd == 'Z' {
				p.ops = append(p.ops, 'Z')
				continue
			}
		} else if cmd == 0 || cmd == 'Z' {
			return p, false
		}
		n := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6}[cmd]
		v := make([]float64, n)
		for j := range v {
			var good bool
			if v[j], good = num(&i); !good {
				return p, false
			}
		}
		switch cmd {
		case 'M', 'L':
			x, y = v[0], v[1]
			p.ops = append(p.ops, cmd)
			p.pts = append(p.pts, x, y)
			if cmd == 'M' {
				cmd = 'L' // more pairs after M are lines
			}
		case 'H', 'V':
			if cmd == 'H' {
				x = v[0]
			} else {
				y = v[0]
			}
			p.ops = append(p.ops, 'L')
			p.pts = append(p.pts, x, y)
		case 'C':
			x, y = v[4], v[5]
			p.ops = append(p.ops, 'C')
			p.pts = append(p.pts, v...)
		}
	}
	return p, len(p.ops) > 0
}

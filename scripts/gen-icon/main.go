package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*clamp01(t)
}

func mixColor(r1, g1, b1, r2, g2, b2, t float64) (float64, float64, float64) {
	return lerp(r1, r2, t), lerp(g1, g2, t), lerp(b1, b2, t)
}

// sdRoundedBox returns signed distance to a rounded rectangle centered at (0,0).
func sdRoundedBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

// sdSegment returns distance from point (px,py) to line segment (ax,ay)-(bx,by).
func sdSegment(px, py, ax, ay, bx, by float64) (dist float64, t float64) {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay), 0
	}
	h := clamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h), h
}

// sampleIcon evaluates RGBA in normalized coordinates u,v in [-1, 1].
// Design: sleek obsidian squircle + Antigravity-inspired luminous upward A-delta prism & orbital core.
func sampleIcon(u, v float64) (r, g, b, a float64) {
	// Rounded squircle mask
	dBox := sdRoundedBox(u, v, 0.92, 0.92, 0.36)
	if dBox > 0.025 {
		return 0, 0, 0, 0
	}
	mask := clamp01((0.012 - dBox) / 0.024)

	// Deep obsidian-navy background with subtle top-left radial glow
	bgGrad := clamp01((v + 1.0) * 0.5)
	r, g, b = mixColor(16, 23, 46, 8, 12, 24, bgGrad)

	// Ambient blue/indigo nebula glow behind the A-chevron
	glowD := math.Hypot(u*0.95, (v+0.06)*1.05)
	glow := math.Exp(-glowD * glowD * 3.2)
	r += glow * 30
	g += glow * 58
	b += glow * 135

	// Subtle crisp inner glass rim
	rimDist := math.Abs(dBox + 0.025)
	if rimDist < 0.022 {
		rimStrength := (1.0 - rimDist/0.022) * 0.28
		// Brighter on top edge
		rimTop := lerp(1.2, 0.45, bgGrad)
		r = lerp(r, 140, rimStrength*rimTop)
		g = lerp(g, 190, rimStrength*rimTop)
		b = lerp(b, 255, rimStrength*rimTop)
	}

	// Antigravity-style bold upward floating A-chevron:
	// Left leg: (-0.46, 0.50) -> (0.0, -0.56)
	// Right leg: (0.0, -0.56) -> (0.46, 0.50)
	// Curved/floating inner orbital bar: (-0.23, 0.16) -> (0.23, 0.16) lifted slightly upward in center
	dLeft, tLeft := sdSegment(u, v, -0.45, 0.50, 0.0, -0.54)
	dRight, tRight := sdSegment(u, v, 0.0, -0.54, 0.45, 0.50)

	// Subtle upward-bowed inner crossbar (zero-gravity arc)
	arcY := 0.19 - 0.075*(1.0-clamp01((u*u)/(0.24*0.24)))
	dBar := math.Hypot(math.Max(math.Abs(u)-0.22, 0), v-arcY)

	// Stroke half-widths
	legWidth := 0.115
	barWidth := 0.072

	dLeg := math.Min(dLeft, dRight)
	dShape := math.Min(dLeg-legWidth, dBar-barWidth)

	// Soft halo around the chevron
	if dShape < 0.28 {
		halo := math.Exp(-math.Max(dShape, 0) * math.Max(dShape, 0) * 42.0) * 0.42
		r += halo * 56
		g += halo * 165
		b += halo * 255
	}

	// Solid anti-aliased fill of the A-chevron with vibrant Cyan -> Google Blue -> Indigo/Violet gradient
	if dShape < 0.02 {
		alpha := clamp01((0.01 - dShape) / 0.02)
		// Horizontal + vertical gradient across the A-shape
		gx := clamp01((u + 0.52) / 1.04)
		gy := clamp01((v + 0.60) / 1.15)

		// Left-to-right: Cyan (#38BDF8) -> Google Blue (#4285F4) -> Electric Indigo (#818CF8)
		var fr, fg, fb float64
		if gx < 0.5 {
			fr, fg, fb = mixColor(56, 212, 255, 66, 138, 255, gx*2.0)
		} else {
			fr, fg, fb = mixColor(66, 138, 255, 148, 128, 255, (gx-0.5)*2.0)
		}
		// Brighter luminous apex at top of the A
		apex := math.Exp(-math.Hypot(u, v+0.54)*math.Hypot(u, v+0.54)*6.0) * 0.45
		fr = lerp(fr, 235, apex)
		fg = lerp(fg, 248, apex)
		fb = lerp(fb, 255, apex)

		// Subtle shading along legs for 3D prism depth
		_ = tLeft
		_ = tRight
		if dRight < dLeft && dBar-barWidth > dLeg-legWidth {
			fr *= lerp(1.0, 0.88, gy)
			fg *= lerp(1.0, 0.88, gy)
		}

		r = lerp(r, fr, alpha)
		g = lerp(g, fg, alpha)
		b = lerp(b, fb, alpha)
	}

	// Small luminous floating star/dot below apex (signature AI spark)
	dOrb := math.Hypot(u, v-0.02) - 0.052
	if dOrb < 0.02 {
		oa := clamp01((0.01 - dOrb) / 0.02)
		r = lerp(r, 240, oa)
		g = lerp(g, 250, oa)
		b = lerp(b, 255, oa)
	}

	return clamp255(r), clamp255(g), clamp255(b), mask * 255.0
}

func clamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func renderSize(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4 // 4x4 supersampling for crisp edges at 16px..256px
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)/float64(ss)) / float64(size)
					fy := (float64(y) + (float64(sy)+0.5)/float64(ss)) / float64(size)
					u := fx*2.0 - 1.0
					v := fy*2.0 - 1.0
					r, g, b, a := sampleIcon(u, v)
					// Premultiply for proper alpha averaging
					alpha01 := a / 255.0
					rSum += r * alpha01
					gSum += g * alpha01
					bSum += b * alpha01
					aSum += a
				}
			}
			n := float64(ss * ss)
			aAvg := aSum / n
			var rOut, gOut, bOut uint8
			if aAvg > 0.5 {
				alpha01 := aAvg / 255.0
				rOut = uint8(math.Round(clamp255((rSum / n) / alpha01)))
				gOut = uint8(math.Round(clamp255((gSum / n) / alpha01)))
				bOut = uint8(math.Round(clamp255((bSum / n) / alpha01)))
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: rOut,
				G: gOut,
				B: bOut,
				A: uint8(math.Round(clamp255(aAvg))),
			})
		}
	}
	return img
}

func writeICO(path string, sizes []int) error {
	type entry struct {
		size int
		png  []byte
	}
	entries := make([]entry, 0, len(sizes))
	for _, s := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, renderSize(s)); err != nil {
			return err
		}
		entries = append(entries, entry{size: s, png: buf.Bytes()})
	}

	var out bytes.Buffer
	// ICONDIR header: reserved=0, type=1 (ICO), count=len(entries)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(entries)))

	offset := uint32(6 + 16*len(entries))
	for _, e := range entries {
		dim := byte(e.size)
		if e.size >= 256 {
			dim = 0 // 0 means 256 in ICO header
		}
		out.WriteByte(dim)                                          // width
		out.WriteByte(dim)                                          // height
		out.WriteByte(0)                                            // color count
		out.WriteByte(0)                                            // reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))      // planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))     // bpp
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(e.png)))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(e.png))
	}
	for _, e := range entries {
		out.Write(e.png)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func main() {
	icoPath := filepath.Join("cmd", "anti-gui", "icon.ico")
	if len(os.Args) > 1 {
		icoPath = os.Args[1]
	}
	sizes := []int{16, 24, 32, 48, 64, 256}
	if err := writeICO(icoPath, sizes); err != nil {
		fmt.Fprintf(os.Stderr, "error writing ICO: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Generated %s (%v)\n", icoPath, sizes)
}

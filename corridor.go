package main

import (
	"math"
)

// The corridor samples a rain texture on the two side walls. Texture
// resolution is chosen from the terminal size so that near-wall cells map
// close to 1:1 to texture cells, which avoids stretched duplicate glyphs.
const (
	corridorWorldPeriod = 48.0 // world depth covered by one corridor texture

	corridorTravel = 3.2 // world units per second at speed 100%

	corridorHalfW = 1.5
	corridorHalfH = 1.5

	corridorFogDist = 10.0
	corridorGain    = 1.45
	maxRayDist      = 40.0
)

// corridorScene renders an endless hallway by casting one ray per terminal
// cell and sampling a scrolling rain texture on the left and right walls.
// The floor and ceiling stay dark so the hallway reads as two walls of rain
// converging toward a vanishing point. The camera moves forward along +Z.
type corridorScene struct {
	g        grid
	cfg      config
	tex      *matrix
	camZ     float64
	t        float64
	colScale float64 // texture columns per world unit along the corridor
}

func newCorridorScene(cfg config, termW, termH int, seed int64) *corridorScene {
	s := &corridorScene{cfg: cfg}
	s.g.configure(termW, termH, cellWFor(cfg))

	tcfg := cfg
	tcfg.wide = false
	tcfg.speed = 1.0
	tw, th := corridorTextureSize(termW, termH)
	s.colScale = float64(tw) / corridorWorldPeriod
	// Wrapping the texture vertically keeps a trail in every column at all
	// times, so the walls read as solid sheets of rain.
	s.tex = newTextureMatrix(tcfg, tw, th, seed^0x7a11, true)
	return s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func corridorTextureSize(termW, termH int) (int, int) {
	if termW < 1 {
		termW = 1
	}
	if termH < 1 {
		termH = 1
	}
	// Near-wall horizontal screen resolution in cells per world unit.
	scale := float64(termW) * float64(termW) / (10.2 * float64(termH))
	scale = math.Max(12, math.Min(96, scale))
	tw := int(math.Round(scale * corridorWorldPeriod))
	th := clampInt(termW/2, 32, 128)
	return tw, th
}

func (s *corridorScene) resize(termW, termH int) {
	s.g.configure(termW, termH, s.g.cellW)
}

func (s *corridorScene) update(dt float64) {
	s.t += dt
	s.camZ += corridorTravel * s.cfg.speed * dt
	s.tex.update(dt)
}

func (s *corridorScene) render() view {
	s.renderCorridor()
	return s.g.view()
}

func (s *corridorScene) setChars(chars []rune, cellW int) {
	s.cfg.chars = chars
	s.cfg.wide = cellW == 2
	s.g.configure(s.g.termW, s.g.h, cellW)
	s.tex.setChars(chars, 1)
}

func (s *corridorScene) scaleSpeed(factor float64) {
	s.cfg.speed *= factor
}

func (s *corridorScene) geometry() (int, int) {
	return s.g.termW, s.g.h
}

// renderCorridor casts a ray per cell into an axis-aligned hallway. Rays that
// hit the side walls sample the rain texture; rays that hit the floor or
// ceiling stay blank.
func (s *corridorScene) renderCorridor() {
	g := &s.g
	tex := s.tex
	if g.w <= 0 || g.h <= 0 {
		return
	}

	physW := float64(g.w*g.cellW) * 0.5
	physH := float64(g.h)
	cx, cy := physW/2, physH/2
	focal := physH * 0.85
	if focal < 1 {
		focal = 1
	}

	// Subtle camera sway: lateral drift plus a vertical bob.
	camX := 0.18 * math.Sin(s.t*0.45)
	camY := 0.10 * math.Sin(s.t*0.33+1.2)

	tw, th := tex.w, tex.h
	cellPW := 0.5 * float64(g.cellW)

	for y := 0; y < g.h; y++ {
		sy := float64(y) + 0.5
		dy := (sy - cy) / focal
		row := y * g.w
		for x := 0; x < g.w; x++ {
			sx := (float64(x) + 0.5) * cellPW
			dx := (sx - cx) / focal

			tHit := math.Inf(1)
			onWall := false
			rightWall := false
			hitY := 0.0

			if dx != 0 {
				var tt, wallX float64
				if dx > 0 {
					wallX = corridorHalfW
					rightWall = true
				} else {
					wallX = -corridorHalfW
				}
				tt = (wallX - camX) / dx
				if tt > 0 && tt < tHit {
					tHit = tt
					onWall = true
					hitY = camY + dy*tt
				}
			}
			if dy != 0 {
				var tt, floorY float64
				if dy > 0 {
					floorY = corridorHalfH
				} else {
					floorY = -corridorHalfH
				}
				tt = (floorY - camY) / dy
				if tt > 0 && tt < tHit {
					tHit = tt
					onWall = false
				}
			}

			if onWall && tHit < maxRayDist {
				u := (s.camZ + tHit) * s.colScale
				if rightWall {
					u += 37
				}
				col := modInt(int(math.Floor(u)), tw)
				v := (hitY + corridorHalfH) / (2 * corridorHalfH) * float64(th)
				rowT := int(math.Floor(v))
				if rowT < 0 {
					rowT = 0
				} else if rowT >= th {
					rowT = th - 1
				}

				if inten := tex.intensity(col, rowT); inten > 0 {
					inten *= corridorGain * math.Exp(-tHit/corridorFogDist)
					if lvl := levelFor(inten, colorLevels); lvl > 0 {
						g.cells[row+x] = cell{r: tex.glyphs[rowT*tw+col], lvl: uint8(lvl)}
						continue
					}
				}
			}
			g.cells[row+x] = cell{}
		}
	}
}

func modInt(v, n int) int {
	v %= n
	if v < 0 {
		v += n
	}
	return v
}

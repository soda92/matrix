package main

// cell is one logical glyph slot: a rune and a palette level (0 = blank).
type cell struct {
	r   rune
	lvl uint8
}

// view is the rendered cell grid handed to the ANSI encoder. w and h count
// glyph slots; the terminal is w*cellW cells wide and h rows tall.
type view struct {
	w, h, termW, cellW int
	cells              []cell
}

// scene is the renderable flat rain implemented by the logical cell grid.
type scene interface {
	resize(termW, termH int)
	update(dt float64)
	render() view
	setChars(chars []rune, cellW int)
	scaleSpeed(factor float64)
	geometry() (termW, h int)
}

func cellWFor(cfg config) int {
	if cfg.wide {
		return 2
	}
	return 1
}

// grid is the shared logical cell buffer. Scenes own one and fill it on every
// render call.
type grid struct {
	w, h, termW, cellW int
	cells              []cell
}

func (g *grid) configure(termW, termH, cellW int) {
	if termW < 1 {
		termW = 1
	}
	if termH < 1 {
		termH = 1
	}
	if cellW < 1 {
		cellW = 1
	}
	g.termW = termW
	g.cellW = cellW
	g.h = termH
	g.w = termW / cellW
	if g.w < 1 {
		g.w = 1
	}
	n := g.w * g.h
	if len(g.cells) != n {
		g.cells = make([]cell, n)
	} else {
		for i := range g.cells {
			g.cells[i] = cell{}
		}
	}
}

func (g *grid) view() view {
	return view{w: g.w, h: g.h, termW: g.termW, cellW: g.cellW, cells: g.cells}
}

// rainScene adapts the classic 2D matrix into the scene interface.
type rainScene struct {
	m *matrix
	g grid
}

func newRainScene(cfg config, termW, termH int, seed int64) *rainScene {
	s := &rainScene{m: newMatrix(cfg, termW, termH, seed)}
	s.sync()
	return s
}

func (s *rainScene) sync() {
	g := &s.g
	g.w, g.h, g.termW, g.cellW = s.m.w, s.m.h, s.m.termW, s.m.cellW
	n := g.w * g.h
	if len(g.cells) != n {
		g.cells = make([]cell, n)
	}
}

func (s *rainScene) resize(termW, termH int) {
	s.m.resize(termW, termH)
	s.sync()
}

func (s *rainScene) update(dt float64) {
	s.m.update(dt)
}

func (s *rainScene) render() view {
	g := &s.g
	for y := 0; y < g.h; y++ {
		row := y * g.w
		for x := 0; x < g.w; x++ {
			lvl := levelFor(s.m.intensity(x, y), colorLevels)
			if lvl == 0 {
				g.cells[row+x] = cell{}
				continue
			}
			g.cells[row+x] = cell{r: s.m.glyphs[row+x], lvl: uint8(lvl)}
		}
	}
	return g.view()
}

func (s *rainScene) setChars(chars []rune, cellW int) {
	s.m.setChars(chars, cellW)
	s.sync()
}

func (s *rainScene) scaleSpeed(factor float64) {
	s.m.scaleSpeed(factor)
}

func (s *rainScene) geometry() (int, int) {
	return s.m.termW, s.m.h
}

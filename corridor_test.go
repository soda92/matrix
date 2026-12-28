package main

import (
	"bytes"
	"reflect"
	"testing"
)

func corridorCfg(wide bool) config {
	cfg := testConfig()
	cfg.wide = wide
	if wide {
		cfg.chars = splitRunes("漢字日本語한국어abc")
	} else {
		cfg.chars = splitRunes("abcdefghijklmnopqrstuvwxyz0123456789")
	}
	cfg.bg = [3]uint8{4, 10, 30}
	cfg.hasBG = true
	return cfg
}

func TestCorridorRendersWalls(t *testing.T) {
	cfg := corridorCfg(false)
	s := newCorridorScene(cfg, 80, 24, 1)
	for i := 0; i < 40; i++ {
		s.update(0.1)
	}
	v := s.render()
	if v.w != 80 || v.h != 24 || v.cellW != 1 || v.termW != 80 {
		t.Fatalf("view = %dx%d cellW=%d termW=%d", v.w, v.h, v.cellW, v.termW)
	}

	lit := 0
	chars := make(map[rune]bool, len(cfg.chars))
	for _, r := range cfg.chars {
		chars[r] = true
	}
	for _, c := range v.cells {
		if c.lvl == 0 {
			continue
		}
		lit++
		if c.lvl > colorLevels {
			t.Fatalf("level %d out of range", c.lvl)
		}
		if !chars[c.r] {
			t.Fatalf("unexpected glyph %q", c.r)
		}
	}
	if lit < len(v.cells)/5 {
		t.Fatalf("only %d of %d cells lit; walls look empty", lit, len(v.cells))
	}

	// The top and bottom center of the screen look at the ceiling and floor,
	// which stay dark so the corridor reads as two walls.
	for _, p := range [][2]int{
		{v.w / 2, 0},
		{v.w/2 - 1, 0},
		{v.w / 2, 1},
		{v.w / 2, v.h - 1},
		{v.w / 2, v.h - 2},
	} {
		if c := v.cells[p[1]*v.w+p[0]]; c.lvl != 0 {
			t.Fatalf("floor/ceiling cell %v is lit", p)
		}
	}
}

func TestCorridorWideWidths(t *testing.T) {
	for _, termW := range []int{40, 41, 1, 2} {
		cfg := corridorCfg(true)
		s := newCorridorScene(cfg, termW, 8, 3)
		pal := newPalette(true)
		pal.update(cfg.hue, cfg.sat)
		frame := newFrameBuf(termW, 8)

		for i := 0; i < 30; i++ {
			s.update(0.05)
			v := s.render()
			if v.w*v.cellW > termW {
				// Tiny terminals cannot fit a wide glyph.
				continue
			}
			out := frame.draw(v, pal, false)
			rows := parseFrameRows(t, out, v.h)
			for y, row := range rows {
				if got := displayWidth(row); got != termW {
					t.Fatalf("termW=%d frame %d row %d: width %d, want %d", termW, i, y, got, termW)
				}
			}
		}
	}
}

func TestCorridorDeterministic(t *testing.T) {
	render := func(seed int64) []cell {
		cfg := corridorCfg(true)
		s := newCorridorScene(cfg, 60, 20, seed)
		for i := 0; i < 25; i++ {
			s.update(0.05)
		}
		v := s.render()
		out := make([]cell, len(v.cells))
		copy(out, v.cells)
		return out
	}
	a := render(7)
	b := render(7)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different corridor frames")
	}
	c := render(8)
	if reflect.DeepEqual(a, c) {
		t.Fatal("different seeds produced identical corridor frames")
	}
}

func TestCorridorResizeAndChars(t *testing.T) {
	cfg := corridorCfg(false)
	s := newCorridorScene(cfg, 40, 10, 4)
	s.update(0.1)
	s.resize(30, 8)
	if w, h := s.geometry(); w != 30 || h != 8 {
		t.Fatalf("geometry = %dx%d, want 30x8", w, h)
	}
	v := s.render()
	if v.w != 30 || v.h != 8 {
		t.Fatalf("view = %dx%d, want 30x8", v.w, v.h)
	}

	s.setChars(splitRunes("漢字日本語"), 2)
	v = s.render()
	if v.cellW != 2 || v.w != 15 || len(v.cells) != 15*8 {
		t.Fatalf("wide view: cellW=%d w=%d cells=%d", v.cellW, v.w, len(v.cells))
	}
	s.setChars([]rune("ab"), 1)
	v = s.render()
	if v.cellW != 1 || v.w != 30 {
		t.Fatalf("narrow view: cellW=%d w=%d", v.cellW, v.w)
	}
}

func TestBlueprintBackground(t *testing.T) {
	opt, err := parseFlags([]string{"-c", "blueprint", "-m", "corridor"})
	if err != nil {
		t.Fatal(err)
	}
	if !opt.cfg.hasBG || opt.cfg.bg != [3]uint8{4, 10, 30} {
		t.Fatalf("blueprint bg = %v (set=%v)", opt.cfg.bg, opt.cfg.hasBG)
	}

	pal := newPalette(true)
	pal.setBackground(rgb{opt.cfg.bg[0], opt.cfg.bg[1], opt.cfg.bg[2]}, opt.cfg.hasBG)
	frame := newFrameBuf(20, 4)
	blank := view{w: 4, h: 2, termW: 20, cellW: 1, cells: make([]cell, 8)}
	out := frame.draw(blank, pal, false)
	if !bytes.Contains(out, []byte("\x1b[48;2;4;10;30m")) {
		t.Fatal("background escape missing from frame")
	}
	if !bytes.HasSuffix(out, []byte("\x1b[0m\x1b[?2026l")) {
		t.Fatal("frame does not reset attributes and close synchronized output")
	}

	pal.setBackground(rgb{}, false)
	out = frame.draw(blank, pal, false)
	if bytes.Contains(out, []byte("\x1b[48;")) {
		t.Fatal("background escape present after clearing it")
	}
	if pal.bgCode != nil {
		t.Fatal("bgCode should be nil when background is disabled")
	}
}

func TestModeFlag(t *testing.T) {
	for _, in := range []string{"corridor", "walls", "wall", "box", "hall", "hallway", "3d", "CORRIDOR"} {
		opt, err := parseFlags([]string{"--mode", in})
		if err != nil {
			t.Fatalf("--mode %q: %v", in, err)
		}
		if opt.mode != "corridor" {
			t.Errorf("--mode %q resolved to %q, want corridor", in, opt.mode)
		}
	}
	for _, in := range []string{"rain", "2d", "flat"} {
		opt, err := parseFlags([]string{"-m", in})
		if err != nil {
			t.Fatalf("-m %q: %v", in, err)
		}
		if opt.mode != "rain" {
			t.Errorf("-m %q resolved to %q, want rain", in, opt.mode)
		}
	}
	opt, err := parseFlags(nil)
	if err != nil || opt.mode != "rain" {
		t.Fatalf("default mode = %q, %v", opt.mode, err)
	}
	if _, err := parseFlags([]string{"-m", "tunnel"}); err == nil {
		t.Error("removed tunnel mode should fail")
	}
}

func BenchmarkCorridorRender(b *testing.B) {
	cfg := corridorCfg(true)
	s := newCorridorScene(cfg, 200, 60, 5)
	pal := newPalette(true)
	pal.update(cfg.hue, cfg.sat)
	frame := newFrameBuf(200, 60)
	for i := 0; i < 20; i++ {
		s.update(0.033)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		frame.draw(s.render(), pal, false)
	}
}

package main

import (
	"bufio"
	"bytes"
	"testing"
)

func testPalette(t *testing.T, truecolor bool) *palette {
	t.Helper()
	p := newPalette(truecolor)
	p.update(0.33, 1.0)
	return p
}

func TestPaletteReverseCodes(t *testing.T) {
	p := testPalette(t, true)
	for lvl := 1; lvl <= colorLevels; lvl++ {
		if !bytes.HasPrefix(p.codes[lvl], []byte("\x1b[38;2;")) {
			t.Fatalf("normal code for level %d = %q", lvl, p.codes[lvl])
		}
		if !bytes.HasPrefix(p.revCodes[lvl], []byte("\x1b[7;38;2;")) {
			t.Fatalf("reverse code for level %d = %q", lvl, p.revCodes[lvl])
		}
		if !bytes.Equal(p.revCodes[lvl][4:], p.codes[lvl][2:]) {
			t.Fatalf("reverse color differs from normal color at level %d", lvl)
		}
	}

	p = testPalette(t, false)
	for lvl := 1; lvl <= colorLevels; lvl++ {
		if !bytes.HasPrefix(p.codes[lvl], []byte("\x1b[38;5;")) {
			t.Fatalf("256-color code for level %d = %q", lvl, p.codes[lvl])
		}
		if !bytes.HasPrefix(p.revCodes[lvl], []byte("\x1b[7;38;5;")) {
			t.Fatalf("256-color reverse code for level %d = %q", lvl, p.revCodes[lvl])
		}
	}
}

func TestReverseStateMachine(t *testing.T) {
	pal := testPalette(t, true)
	frame := newFrameBuf(6, 1)
	v := view{
		w: 6, h: 1, termW: 6, cellW: 1,
		cells: []cell{
			{r: 'A', lvl: 20},
			{r: 'B', lvl: 10},
			{},
			{r: 'C', lvl: 25},
			{},
			{},
		},
	}

	rev := frame.draw(v, pal, false, true)
	if n := bytes.Count(rev, []byte("\x1b[7;38;")); n != 2 {
		t.Fatalf("reverse enables = %d, want 2 (one per lit run)\n%q", n, rev)
	}
	if n := bytes.Count(rev, []byte("\x1b[27m")); n != 2 {
		t.Fatalf("reverse disables = %d, want 2 (one after each run)\n%q", n, rev)
	}

	wantRun := append(append([]byte{}, pal.revCodes[20]...), 'A')
	wantRun = append(wantRun, pal.codes[10]...)
	wantRun = append(wantRun, 'B')
	wantRun = append(wantRun, "\x1b[27m"...)
	wantRun = append(wantRun, ' ')
	if !bytes.Contains(rev, wantRun) {
		t.Fatalf("lit run not encoded as expected:\n got %q\nwant %q", rev, wantRun)
	}
	if !bytes.HasSuffix(rev, []byte("\x1b[0m\x1b[?2026l")) {
		t.Fatalf("frame does not end with reset + sync end: %q", rev)
	}

	fwd := frame.draw(v, pal, false, false)
	if bytes.Contains(fwd, []byte("\x1b[7;38;")) || bytes.Contains(fwd, []byte("\x1b[27m")) {
		t.Fatalf("forward frame contains reverse attributes: %q", fwd)
	}
	wantFwd := append(append([]byte{}, pal.codes[20]...), 'A')
	wantFwd = append(wantFwd, pal.codes[10]...)
	wantFwd = append(wantFwd, 'B')
	if !bytes.Contains(fwd, wantFwd) {
		t.Fatalf("forward lit run not encoded as expected: %q", fwd)
	}
}

func TestReverseSkipsLowLevels(t *testing.T) {
	pal := testPalette(t, true)
	frame := newFrameBuf(3, 1)
	v := view{
		w: 3, h: 1, termW: 3, cellW: 1,
		cells: []cell{
			{r: 'X', lvl: 1},
			{r: 'Y', lvl: 2},
			{r: 'Z', lvl: 3},
		},
	}

	rev := frame.draw(v, pal, false, true)
	if bytes.Contains(rev, append(append([]byte{}, pal.revCodes[1]...), 'X')) ||
		bytes.Contains(rev, append(append([]byte{}, pal.revCodes[2]...), 'Y')) ||
		bytes.Contains(rev, append(append([]byte{}, pal.codes[1]...), 'X')) ||
		bytes.Contains(rev, append(append([]byte{}, pal.codes[2]...), 'Y')) {
		t.Fatalf("levels below reverseMinLevel should be blank in reverse mode: %q", rev)
	}
	if !bytes.Contains(rev, append(append([]byte{}, pal.revCodes[3]...), 'Z')) {
		t.Fatalf("level %d should be rendered in reverse mode: %q", reverseMinLevel, rev)
	}

	fwd := frame.draw(v, pal, false, false)
	for lvl, r := range map[int]byte{1: 'X', 2: 'Y', 3: 'Z'} {
		seq := append(append([]byte{}, pal.codes[lvl]...), r)
		if !bytes.Contains(fwd, seq) {
			t.Fatalf("forward mode should render level %d: %q", lvl, fwd)
		}
	}
}

func TestReverseWidePaddingAndWidths(t *testing.T) {
	pal := testPalette(t, true)
	frame := newFrameBuf(4, 1)
	v := view{
		w: 2, h: 1, termW: 4, cellW: 2,
		cells: []cell{
			{r: 'A', lvl: 20}, // narrow glyph padded to two cells
			{r: '漢', lvl: 25},
		},
	}
	out := frame.draw(v, pal, false, true)
	want := append(append([]byte{}, pal.revCodes[20]...), 'A', ' ')
	want = append(want, pal.codes[25]...)
	want = append(want, "漢"...)
	if !bytes.Contains(out, want) {
		t.Fatalf("wide reverse cells not encoded as one block per slot:\n got %q\nwant %q", out, want)
	}
	rows := parseFrameRows(t, out, 1)
	if got := displayWidth(rows[0]); got != 4 {
		t.Fatalf("row width = %d, want 4", got)
	}

	// Odd terminal width leaves one filler cell that must not stay reversed.
	frame41 := newFrameBuf(5, 1)
	v41 := view{
		w: 2, h: 1, termW: 5, cellW: 2,
		cells: []cell{{r: '漢', lvl: 20}, {r: '字', lvl: 25}},
	}
	out41 := frame41.draw(v41, pal, false, true)
	if n := bytes.Count(out41, []byte("\x1b[27m")); n != 1 {
		t.Fatalf("reverse disables = %d, want 1 before the leftover cell\n%q", n, out41)
	}
	rows41 := parseFrameRows(t, out41, 1)
	if got := displayWidth(rows41[0]); got != 5 {
		t.Fatalf("row width = %d, want 5", got)
	}
}

func TestBlueprintBackground(t *testing.T) {
	opt, err := parseFlags([]string{"-c", "blueprint", "-R"})
	if err != nil {
		t.Fatal(err)
	}
	if !opt.cfg.hasBG || opt.cfg.bg != [3]uint8{4, 10, 30} {
		t.Fatalf("blueprint bg = %v (set=%v)", opt.cfg.bg, opt.cfg.hasBG)
	}
	if !opt.cfg.reverse {
		t.Fatal("-R should enable reverse mode")
	}

	pal := newPalette(true)
	pal.setBackground(rgb{opt.cfg.bg[0], opt.cfg.bg[1], opt.cfg.bg[2]}, opt.cfg.hasBG)
	frame := newFrameBuf(20, 4)
	blank := view{w: 4, h: 2, termW: 20, cellW: 1, cells: make([]cell, 8)}
	out := frame.draw(blank, pal, false, true)
	if !bytes.HasPrefix(out, []byte("\x1b[?2026h\x1b[48;2;4;10;30m")) {
		t.Fatalf("frame does not start with sync + background: %q", out)
	}
	if bytes.Contains(out, []byte("\x1b[7;38;")) {
		t.Fatalf("blank frame should not enable reverse: %q", out)
	}
	if !bytes.HasSuffix(out, []byte("\x1b[0m\x1b[?2026l")) {
		t.Fatalf("frame does not reset attributes and close synchronized output: %q", out)
	}

	pal.setBackground(rgb{}, false)
	out = frame.draw(blank, pal, false, true)
	if bytes.Contains(out, []byte("\x1b[48;")) {
		t.Fatal("background escape present after clearing it")
	}
	if pal.bgCode != nil {
		t.Fatal("bgCode should be nil when background is disabled")
	}
}

func TestReverseFlagAndKey(t *testing.T) {
	for _, args := range [][]string{{"-R"}, {"--reverse"}} {
		opt, err := parseFlags(args)
		if err != nil {
			t.Fatal(err)
		}
		if !opt.cfg.reverse {
			t.Errorf("%v did not enable reverse mode", args)
		}
	}
	opt, err := parseFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	if opt.cfg.reverse {
		t.Error("reverse mode should default to off")
	}

	a := newApp(options{cfg: testConfig(), name: "green", lang: "classic", seed: 1})
	if a.cfg.reverse {
		t.Fatal("reverse should start off")
	}
	if a.handleKey('v') {
		t.Fatal("v should not quit")
	}
	if !a.cfg.reverse {
		t.Fatal("v should toggle reverse on")
	}
	a.handleKey('V')
	if a.cfg.reverse {
		t.Fatal("V should toggle reverse off")
	}
}

func TestHeadlessReverseFrames(t *testing.T) {
	opt := options{
		cfg:    testConfig(),
		name:   "green",
		lang:   "classic",
		seed:   99,
		frames: 3,
		width:  40,
		height: 12,
	}
	opt.cfg.reverse = true
	a := newApp(opt)
	var buf bytes.Buffer
	a.out = bufio.NewWriter(&buf)
	if err := a.runFrames(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if !bytes.Contains(out, []byte("\x1b[7;38;2;")) {
		t.Fatal("reverse capture frames contain no reverse color codes")
	}
	if got := bytes.Count(out, []byte("\x1b[?2026h")); got != opt.frames {
		t.Fatalf("frame count = %d, want %d", got, opt.frames)
	}
}

func benchmarkDraw(b *testing.B, reverse bool) {
	cfg := testConfig()
	s := newRainScene(cfg, 200, 60, 5)
	pal := newPalette(true)
	pal.update(0.33, 1.0)
	frame := newFrameBuf(200, 60)
	for i := 0; i < 20; i++ {
		s.update(0.033)
	}
	b.ReportAllocs()
	b.ResetTimer()
	bytesPerFrame := 0
	for i := 0; i < b.N; i++ {
		bytesPerFrame = len(frame.draw(s.render(), pal, false, reverse))
	}
	b.StopTimer()
	b.ReportMetric(float64(bytesPerFrame), "bytes/frame")
}

func BenchmarkDrawForward200x60(b *testing.B) {
	benchmarkDraw(b, false)
}

func BenchmarkDrawReverse200x60(b *testing.B) {
	benchmarkDraw(b, true)
}

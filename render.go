package main

import (
	"strconv"
	"unicode/utf8"
)

// Synchronized output: terminals that support it flip the whole frame at
// once, which removes tearing while the rain scrolls.
const (
	syncStart = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

// frameBuf renders one full screen into a single buffer so the frame can be
// written with one syscall.
type frameBuf struct {
	buf []byte
}

func newFrameBuf(w, h int) *frameBuf {
	// Worst case is a truecolor escape plus a rune for every cell.
	return &frameBuf{buf: make([]byte, 0, w*h*22+h*8+64)}
}

// reverseMinLevel is the lowest palette level drawn in reverse mode. Levels
// below it are nearly canvas-colored, so skipping them keeps the block look
// crisp and saves a full SGR sequence per cell.
const reverseMinLevel = 3

func (f *frameBuf) draw(v view, pal *palette, bold, reverse bool) []byte {
	buf := f.buf[:0]
	buf = append(buf, syncStart...)
	if len(pal.bgCode) > 0 {
		buf = append(buf, pal.bgCode...)
	}
	if bold {
		buf = append(buf, "\x1b[1m"...)
	}
	revOn := false
	for y := 0; y < v.h; y++ {
		buf = appendCursor(buf, y+1)
		row := y * v.w
		for x := 0; x < v.w; x++ {
			c := v.cells[row+x]
			lit := c.lvl != 0 && c.r != 0
			if lit && reverse && int(c.lvl) < reverseMinLevel {
				lit = false
			}
			if !lit {
				if revOn {
					buf = append(buf, "\x1b[27m"...)
					revOn = false
				}
				for i := 0; i < v.cellW; i++ {
					buf = append(buf, ' ')
				}
				continue
			}
			level := int(c.lvl)
			if level >= len(pal.codes) {
				level = len(pal.codes) - 1
			}
			switch {
			case !reverse:
				buf = append(buf, pal.codes[level]...)
			case revOn:
				// Already reversed: only the foreground color changes.
				buf = append(buf, pal.codes[level]...)
			default:
				buf = append(buf, pal.revCodes[level]...)
				revOn = true
			}
			buf = utf8.AppendRune(buf, c.r)
			// A narrow glyph in a wide cell needs a filler so the next
			// glyph lands in the right terminal column.
			if v.cellW == 2 && !isWideRune(c.r) {
				buf = append(buf, ' ')
			}
		}
		if leftover := v.termW - v.w*v.cellW; leftover > 0 {
			if revOn {
				buf = append(buf, "\x1b[27m"...)
				revOn = false
			}
			for i := 0; i < leftover; i++ {
				buf = append(buf, ' ')
			}
		}
	}
	buf = append(buf, "\x1b[0m"...)
	buf = append(buf, syncEnd...)
	f.buf = buf
	return buf
}

func appendCursor(buf []byte, row int) []byte {
	buf = append(buf, "\x1b["...)
	buf = strconv.AppendInt(buf, int64(row), 10)
	buf = append(buf, ";1H"...)
	return buf
}

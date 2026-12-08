package cmd

import (
	"io"
	"os"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// isTerminal reports whether w is a terminal.
func isTerminal(w any) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// termWriter drops control characters on their way to a terminal: page text,
// titles and answers are written by third parties, and an escape sequence in
// them would otherwise reach the terminal (window title, links, clipboard).
// Newlines and tabs pass; so do all printable runes. Piped output is not
// wrapped and stays byte-exact.
type termWriter struct {
	w    io.Writer
	pend []byte // an incomplete UTF-8 sequence held until the next Write
}

func newTermWriter(w io.Writer) *termWriter { return &termWriter{w: w} }

func (t *termWriter) Write(p []byte) (int, error) {
	buf := append(t.pend, p...)
	t.pend = nil
	if i := incompleteTail(buf); i >= 0 {
		t.pend = append([]byte(nil), buf[i:]...)
		buf = buf[:i]
	}
	if _, err := t.w.Write(cleanTerminal(buf)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// cleanTerminal keeps printable runes, newlines and tabs; it drops control
// characters (C0, DEL, C1) and bytes that are not valid UTF-8.
func cleanTerminal(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		switch {
		case r == utf8.RuneError && size == 1:
		case r == '\n' || r == '\t' || !unicode.IsControl(r):
			out = append(out, b[:size]...)
		}
		b = b[size:]
	}
	return out
}

// incompleteTail returns where a trailing, not yet complete UTF-8 sequence
// starts, or -1.
func incompleteTail(b []byte) int {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax+1; i-- {
		if utf8.RuneStart(b[i]) {
			if b[i] >= utf8.RuneSelf && !utf8.FullRune(b[i:]) {
				return i
			}
			return -1
		}
	}
	return -1
}

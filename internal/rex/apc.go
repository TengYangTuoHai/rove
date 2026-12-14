package rex

// A terminal's data connection interleaves two kinds of bytes: what the
// program wrote, and Rex's own messages. Rex marks its messages as an APC
// escape sequence whose body starts with rex1, then the channel nonce and the
// message as JSON:
//
//	ESC _ rex1;<nonce>;<json> ESC \
//
// The nonce is what tells a real message from one a program printed. A
// terminal emulator skips an APC it does not know, which keeps the screen
// right, but the messages say things the emulator cannot work out alone: the
// grid, the cell size, and the default colors. This file reads them, and
// passes everything else through untouched.

import (
	"encoding/json"
	"strconv"
)

// apcStart and apcEnd bracket an APC escape sequence: ESC _ and ESC \.
const (
	apcIntro = 0x1b // ESC
	apcStart = '_'
	apcEnd   = '\\'
	// apcLimit is the largest message this reads. A program that opens an APC
	// and never closes it must not swallow the stream, so a body longer than
	// this is passed through as it came.
	apcLimit = 1 << 16
)

// ControlMessage is one message Rex placed in a terminal's stream. Type says
// what it is, and the rest of the JSON holds its fields.
type ControlMessage struct {
	Type string
	JSON json.RawMessage
}

// Resize is the size a terminal's grid has, as one of Rex's messages reports
// it. One follows the opening snapshot, and another each time the size
// changes.
type Resize struct {
	Cols  int `json:"cols"`
	Rows  int `json:"rows"`
	CellW int `json:"cell_width_px"`
	CellH int `json:"cell_height_px"`
	Owner *string
}

// Theme is the terminal's default colors, as one of Rex's messages reports
// them. A color that is left out is the built-in one.
type Theme struct {
	Foreground string   `json:"foreground"`
	Background string   `json:"background"`
	Cursor     string   `json:"cursor"`
	Palette    []string `json:"palette"`
	Scheme     string   `json:"scheme"`
}

// ChildExited says the program in the terminal ended. No more output follows,
// but the stream stays open.
type ChildExited struct {
	ExitCode *int `json:"exit_code"`
}

// apcReader splits a stream into what a program wrote and the messages Rex
// placed in it. It is fed a chunk at a time, so a message may straddle two
// chunks.
type apcReader struct {
	nonce string
	// state is where the reader is: 0 in the stream, 1 after ESC, 2 in an APC
	// body.
	state int
	// body collects an APC's content while state is 2.
	body []byte
	// passthrough collects what to hand the terminal, which is everything but
	// Rex's own messages.
	passthrough []byte
	// messages are the ones read out of the last chunk.
	messages []ControlMessage
}

// newAPCReader reads a stream whose Rex messages carry nonce.
func newAPCReader(nonce uint64) *apcReader {
	return &apcReader{nonce: strconv.FormatUint(nonce, 10)}
}

// feed reads one chunk. It returns what to hand the terminal, and the Rex
// messages that chunk held.
func (r *apcReader) feed(chunk []byte) (pass []byte, messages []ControlMessage) {
	r.passthrough = r.passthrough[:0]
	r.messages = r.messages[:0]
	for i := 0; i < len(chunk); i++ {
		c := chunk[i]
		switch r.state {
		case 0:
			if c == apcIntro {
				r.state = 1
				continue
			}
			r.passthrough = append(r.passthrough, c)
		case 1:
			if c == apcStart {
				// An APC: read its body until ESC \.
				r.state = 2
				r.body = r.body[:0]
				continue
			}
			// Not an APC. Both bytes belong to the program: the ESC, and this
			// one, which starts whatever sequence it really is.
			r.passthrough = append(r.passthrough, apcIntro)
			if c == apcIntro {
				r.state = 1 // another ESC, still waiting for its kind
				continue
			}
			r.state = 0
			r.passthrough = append(r.passthrough, c)
		case 2:
			if c == apcIntro {
				// The terminator is ESC \, so the next byte decides.
				r.state = 3
				continue
			}
			if len(r.body) >= apcLimit {
				// Too long to be a message: hand it on as it came, so the
				// program's own bytes are not lost.
				r.flushAsProgram()
				r.state = 1
				if c == apcIntro {
					continue
				}
				r.state = 0
				r.passthrough = append(r.passthrough, c)
				continue
			}
			r.body = append(r.body, c)
		case 3:
			if c == apcEnd {
				// A complete APC. A Rex message is kept back; anything else
				// goes on to the terminal.
				r.finishAPC()
				r.state = 0
				continue
			}
			// The body held an ESC that was not the terminator, so both bytes
			// are part of it.
			r.body = append(r.body, apcIntro)
			if c == apcIntro {
				r.state = 3
				continue
			}
			if len(r.body) >= apcLimit {
				r.flushAsProgram()
				r.state = 0
				r.passthrough = append(r.passthrough, c)
				continue
			}
			r.body = append(r.body, c)
			r.state = 2
		}
	}
	return append([]byte(nil), r.passthrough...), append([]ControlMessage(nil), r.messages...)
}

// flushAsProgram hands a half-read APC to the terminal as it came, with its
// introducer, so that a program's own sequence is not lost.
func (r *apcReader) flushAsProgram() {
	r.passthrough = append(r.passthrough, apcIntro, apcStart)
	r.passthrough = append(r.passthrough, r.body...)
	r.body = r.body[:0]
}

// finishAPC reads a complete APC. A Rex message is parsed and its message
// list; anything else, including a message whose nonce does not match, is
// passed through as it came.
func (r *apcReader) finishAPC() {
	body := r.body
	r.body = r.body[:0]
	_, rest, ok := cut(body, "rex1;")
	if !ok {
		r.passAPC(body)
		return
	}
	nonce, jsonPart, ok := cut(rest, ";")
	if !ok || string(nonce) != r.nonce {
		// Another nonce means a program printed something that looks like a
		// message, so it belongs to the program.
		r.passAPC(body)
		return
	}
	var outer struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(jsonPart, &outer); err != nil || outer.Type == "" {
		// A message this cannot read is still Rex's, so it stays off the
		// screen.
		return
	}
	r.messages = append(r.messages, ControlMessage{Type: outer.Type, JSON: append(json.RawMessage(nil), jsonPart...)})
}

// passAPC hands a complete APC to the terminal as it came, terminator and all,
// so that a program's own sequence reaches the emulator unchanged.
func (r *apcReader) passAPC(body []byte) {
	r.passthrough = append(r.passthrough, apcIntro, apcStart)
	r.passthrough = append(r.passthrough, body...)
	r.passthrough = append(r.passthrough, apcIntro, apcEnd)
}

// cut splits b at the first occurrence of sep.
func cut(b []byte, sep string) (before, after []byte, ok bool) {
	for i := 0; i+len(sep) <= len(b); i++ {
		match := true
		for j := 0; j < len(sep); j++ {
			if b[i+j] != sep[j] {
				match = false
				break
			}
		}
		if match {
			return b[:i], b[i+len(sep):], true
		}
	}
	return b, nil, false
}

// resizeOf reads a resize message, reporting whether it was one.
func resizeOf(m ControlMessage) (Resize, bool) {
	if m.Type != "resize" {
		return Resize{}, false
	}
	var r Resize
	if err := json.Unmarshal(m.JSON, &r); err != nil {
		return Resize{}, false
	}
	return r, true
}

// themeOf reads a theme message, reporting whether it was one.
func themeOf(m ControlMessage) (Theme, bool) {
	if m.Type != "theme" {
		return Theme{}, false
	}
	var t Theme
	if err := json.Unmarshal(m.JSON, &t); err != nil {
		return Theme{}, false
	}
	return t, true
}

// childExitedOf reads a child_exited message, reporting whether it was one.
func childExitedOf(m ControlMessage) (ChildExited, bool) {
	if m.Type != "child_exited" {
		return ChildExited{}, false
	}
	var e ChildExited
	if err := json.Unmarshal(m.JSON, &e); err != nil {
		return ChildExited{}, false
	}
	return e, true
}

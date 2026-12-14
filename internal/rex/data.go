package rex

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

// DataSubprotocol is the subprotocol a terminal's data connection speaks.
const DataSubprotocol = "rex.data.terminal.v1"

// dataReadLimit is the largest message a data connection may deliver. The
// server sends at most 64 KiB per message, and a terminal's opening snapshot
// can fill several, so the limit is well above one message.
const dataReadLimit = 8 << 20

// Handshake markers, as the data connection's fixed messages name them.
const (
	msgHello   = 0x01
	msgResume  = 0x02
	msgWelcome = 0x81
	msgReject  = 0x82
)

// RejectReason is why the server refused a data connection. A reason this
// package does not know is a failure all the same.
type RejectReason byte

const (
	RejectBadTicket RejectReason = 0x01 // unknown, spent, expired or another user's ticket
	RejectInUse     RejectReason = 0x02 // this client already has a connection to the source
	RejectNoStream  RejectReason = 0x03 // the stream is not available
	RejectTooMany   RejectReason = 0x04 // opening it would pass a limit
	RejectMalformed RejectReason = 0x05 // the handshake was malformed or late
	RejectServer    RejectReason = 0x06 // the server failed
	RejectProtocol  RejectReason = 0x07 // the ticket was issued for another subprotocol
)

func (r RejectReason) String() string {
	switch r {
	case RejectBadTicket:
		return "the ticket is unknown, spent, expired or issued to someone else"
	case RejectInUse:
		return "this client already has a connection to the same data source"
	case RejectNoStream:
		return "the stream is not available"
	case RejectTooMany:
		return "opening the connection would pass a limit"
	case RejectMalformed:
		return "the handshake was malformed or did not arrive in time"
	case RejectServer:
		return "the server failed"
	case RejectProtocol:
		return "the ticket was issued for another subprotocol"
	}
	return fmt.Sprintf("the server refused the connection (%#02x)", byte(r))
}

// RejectError is the server's answer to a handshake it does not accept.
type RejectError struct{ Reason RejectReason }

func (e *RejectError) Error() string { return "rex: data: " + e.Reason.String() }

// Data is one stream of a block's output.
type Data struct {
	conn *websocket.Conn
	// Nonce marks the server's own messages inside the stream, so that text a
	// program printed that looks like one can be told apart from it.
	Nonce uint64
	// ResumeFor is how long the server keeps the stream for a resume.
	ResumeFor time.Duration

	// received counts the stream's bytes as this package read them, which a
	// resume must name exactly.
	received uint64
	token    [16]byte
}

// OpenData opens a data connection to one block's terminal output. The control
// connection must be attached to the session, and its client must own the
// block for the server to resize it to what this app shows.
func (c *Client) OpenData(ctx context.Context, session, block string) (*Data, error) {
	var ticket struct {
		Ticket      string `json:"ticket"`
		ExpiresInMs int    `json:"expires_in_ms"`
	}
	err := c.CallInto(ctx, "data.connect", map[string]any{
		"session_id":  session,
		"block_id":    block,
		"data_ref_id": "terminal",
		"subprotocol": DataSubprotocol,
	}, &ticket)
	if err != nil {
		return nil, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(ticket.Ticket)
	if err != nil {
		return nil, fmt.Errorf("rex: ticket: %w", err)
	}
	if len(raw) != 16 {
		return nil, fmt.Errorf("rex: ticket is %d bytes, want 16", len(raw))
	}
	conn, err := dial(ctx, c.endpoint, "/api/data", DataSubprotocol)
	if err != nil {
		return nil, err
	}
	// A data message holds at most 64 KiB of stream, and the connection
	// starts with a snapshot of the terminal, which can be larger than the
	// default read limit. The server's own limit is the one that binds.
	conn.SetReadLimit(dataReadLimit)
	d := &Data{conn: conn}
	if err := d.handshake(ctx, raw); err != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return nil, err
	}
	return d, nil
}

// handshake sends the HELLO and reads the WELCOME or the REJECT, each one
// binary message.
func (d *Data) handshake(ctx context.Context, ticket []byte) error {
	hello := make([]byte, 17)
	hello[0] = msgHello
	copy(hello[1:], ticket)
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := d.conn.Write(writeCtx, websocket.MessageBinary, hello); err != nil {
		return fmt.Errorf("rex: data hello: %w", err)
	}
	readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
	defer cancelRead()
	kind, msg, err := d.conn.Read(readCtx)
	if err != nil {
		return fmt.Errorf("rex: data welcome: %w", err)
	}
	if kind != websocket.MessageBinary || len(msg) == 0 {
		return errors.New("rex: data welcome was not a binary message")
	}
	switch msg[0] {
	case msgWelcome:
		if len(msg) != 32 {
			return fmt.Errorf("rex: data welcome is %d bytes, want 32", len(msg))
		}
		copy(d.token[:], msg[1:17])
		// Bytes 17..20 are zero, then how long a resume is kept, then the
		// channel nonce.
		d.ResumeFor = time.Duration(binary.LittleEndian.Uint32(msg[20:24])) * time.Millisecond
		d.Nonce = binary.LittleEndian.Uint64(msg[24:32])
		return nil
	case msgReject:
		if len(msg) < 2 {
			return errors.New("rex: data reject has no reason")
		}
		return &RejectError{Reason: RejectReason(msg[1])}
	}
	return fmt.Errorf("rex: data handshake answered %#02x", msg[0])
}

// Read returns the stream's bytes as they arrive, one WebSocket message at a
// time. Where one message ends and the next begins has no meaning; only their
// order does.
func (d *Data) Read(ctx context.Context) ([]byte, error) {
	kind, msg, err := d.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	if kind != websocket.MessageBinary {
		return nil, errors.New("rex: data connection sent a text message")
	}
	d.received += uint64(len(msg))
	return msg, nil
}

// Received is how many stream bytes this package has read, which a resume
// names. It counts only bytes Read returned, not what a library buffered.
func (d *Data) Received() uint64 { return d.received }

// Close ends the stream. A stream ends only when it is closed cleanly: any
// other end leaves the server holding it for a resume.
func (d *Data) Close() error {
	return d.conn.Close(websocket.StatusNormalClosure, "")
}

// SetEndpoint records the server address a client connected to, so its data
// connections reach the same one.
func (c *Client) SetEndpoint(endpoint string) { c.endpoint = endpoint }

// resume reopens a dropped stream where it stopped. It needs no ticket and no
// control connection.
func (d *Data) resume(ctx context.Context, endpoint string) error {
	conn, err := dial(ctx, endpoint, "/api/data", DataSubprotocol)
	if err != nil {
		return err
	}
	msg := make([]byte, 25)
	msg[0] = msgResume
	copy(msg[1:17], d.token[:])
	binary.LittleEndian.PutUint64(msg[17:25], d.received)
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Write(writeCtx, websocket.MessageBinary, msg); err != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return fmt.Errorf("rex: data resume: %w", err)
	}
	readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
	defer cancelRead()
	kind, reply, err := conn.Read(readCtx)
	if err != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return fmt.Errorf("rex: data resume welcome: %w", err)
	}
	if kind != websocket.MessageBinary || len(reply) == 0 {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return errors.New("rex: data resume answer was not a binary message")
	}
	if reply[0] == msgReject {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		if len(reply) < 2 {
			return errors.New("rex: data resume rejected without a reason")
		}
		return &RejectError{Reason: RejectReason(reply[1])}
	}
	if reply[0] != msgWelcome || len(reply) != 32 {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return fmt.Errorf("rex: data resume answered %#02x", reply[0])
	}
	_ = d.conn.Close(websocket.StatusNormalClosure, "")
	d.conn = conn
	copy(d.token[:], reply[1:17])
	return nil
}

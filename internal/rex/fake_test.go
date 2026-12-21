package rex

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeRex is a small in-process Rex server for protocol tests: enough of the
// control and data connections to exercise reconnect, resume and the backend's
// calls without a Rex installation on the machine.
type fakeRex struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	hellos  []fakeHello
	control []*websocket.Conn
	respond func(method string, params json.RawMessage) (any, *Error)
	nextTok int

	dataTicket  [16]byte
	dataToken   [16]byte
	dataPayload []byte
	dataCut     int // bytes sent before the first drop; len(payload) means no drop
	dataConns   []*websocket.Conn
	resumes     []uint64
	resumeMs    int
	nonce       uint64
}

type fakeHello struct {
	ReconnectToken string `json:"reconnect_token"`
	Resumed        bool
}

func newFakeRex(t *testing.T) *fakeRex {
	t.Helper()
	f := &fakeRex{
		t:          t,
		dataTicket: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		dataToken:  [16]byte{21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36},
		resumeMs:   5000,
		nonce:      0x1122334455667788,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/control", f.serveControl)
	mux.HandleFunc("/api/data", f.serveData)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(func() {
		f.dropControl()
		f.srv.Close()
	})
	return f
}

func (f *fakeRex) endpoint() string { return f.srv.Listener.Addr().String() }

func (f *fakeRex) config() Config {
	return Config{Endpoint: f.endpoint(), Client: ClientInfo{Kind: "agent", Name: "rove-test", Version: "0.0.0"}}
}

func (f *fakeRex) connect(t *testing.T) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, f.config())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func (f *fakeRex) serveControl(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Protocol}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := context.Background()
	hello, err := readJSONMessage(conn, ctx)
	if err != nil {
		return
	}
	var message struct {
		Type           string `json:"type"`
		ReconnectToken string `json:"reconnect_token"`
	}
	_ = json.Unmarshal(hello, &message)
	f.mu.Lock()
	resumed := message.ReconnectToken != "" && message.ReconnectToken == f.tokenLocked()
	f.nextTok++
	token := "token-" + itoa(f.nextTok)
	f.hellos = append(f.hellos, fakeHello{ReconnectToken: message.ReconnectToken, Resumed: resumed})
	f.control = append(f.control, conn)
	f.mu.Unlock()
	welcome := map[string]any{
		"type": "welcome", "protocol": Protocol, "api_revision": APIRevision,
		"limits": map[string]any{"max_message_bytes": 1 << 20},
		"client": map[string]any{"id": "client:test", "reconnect_token": token, "resumed": resumed},
	}
	if err := writeJSONMessage(conn, ctx, welcome); err != nil {
		return
	}
	for {
		data, err := readJSONMessage(conn, ctx)
		if err != nil {
			return
		}
		var req struct {
			Type    string          `json:"type"`
			ID      string          `json:"id"`
			Method  string          `json:"method"`
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(data, &req) != nil || req.Type != "request" {
			continue
		}
		var result any = map[string]any{}
		var callErr *Error
		if req.Method == "data.connect" {
			result = map[string]any{
				"ticket":        base64.RawURLEncoding.EncodeToString(f.dataTicket[:]),
				"expires_in_ms": 60000,
			}
		} else if f.respond != nil {
			result, callErr = f.respond(req.Method, req.Payload)
		}
		reply := map[string]any{"type": "response", "id": req.ID, "seq": 0}
		if callErr != nil {
			reply["error"] = callErr
		} else {
			reply["payload"] = result
		}
		if err := writeJSONMessage(conn, ctx, reply); err != nil {
			return
		}
	}
}

func (f *fakeRex) tokenLocked() string {
	if f.nextTok == 0 {
		return ""
	}
	return "token-" + itoa(f.nextTok)
}

func (f *fakeRex) dropControl() {
	f.mu.Lock()
	conns := append([]*websocket.Conn(nil), f.control...)
	f.control = nil
	f.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close(websocket.StatusGoingAway, "test drop")
	}
}

func (f *fakeRex) serveData(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{DataSubprotocol}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := context.Background()
	kind, msg, err := conn.Read(ctx)
	if err != nil || kind != websocket.MessageBinary || len(msg) == 0 {
		return
	}
	f.mu.Lock()
	switch msg[0] {
	case msgHello:
		if len(msg) < 17 || string(msg[1:17]) != string(f.dataTicket[:]) {
			f.mu.Unlock()
			_ = conn.Write(ctx, websocket.MessageBinary, []byte{msgReject, byte(RejectBadTicket)})
			return
		}
		f.dataConns = append(f.dataConns, conn)
		cut := f.dataCut
		if cut <= 0 || cut > len(f.dataPayload) {
			cut = len(f.dataPayload)
		}
		first := append([]byte(nil), f.dataPayload[:cut]...)
		payload := f.dataPayload
		f.mu.Unlock()
		if err := f.sendDataWelcome(conn, ctx); err != nil {
			return
		}
		if len(first) > 0 {
			if err := conn.Write(ctx, websocket.MessageBinary, first); err != nil {
				return
			}
		}
		if cut < len(payload) {
			_ = conn.Close(websocket.StatusGoingAway, "test drop")
			return
		}
		// Hold the connection until the client closes it.
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	case msgResume:
		if len(msg) < 25 {
			f.mu.Unlock()
			return
		}
		received := binary.LittleEndian.Uint64(msg[17:25])
		f.resumes = append(f.resumes, received)
		if string(msg[1:17]) != string(f.dataToken[:]) {
			f.mu.Unlock()
			_ = conn.Write(ctx, websocket.MessageBinary, []byte{msgReject, byte(RejectBadTicket)})
			return
		}
		if received > uint64(len(f.dataPayload)) {
			f.mu.Unlock()
			_ = conn.Write(ctx, websocket.MessageBinary, []byte{msgReject, byte(RejectMalformed)})
			return
		}
		rest := append([]byte(nil), f.dataPayload[received:]...)
		f.dataConns = append(f.dataConns, conn)
		f.mu.Unlock()
		if err := f.sendDataWelcome(conn, ctx); err != nil {
			return
		}
		if len(rest) > 0 {
			if err := conn.Write(ctx, websocket.MessageBinary, rest); err != nil {
				return
			}
		}
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	default:
		f.mu.Unlock()
	}
}

func (f *fakeRex) sendDataWelcome(conn *websocket.Conn, ctx context.Context) error {
	f.mu.Lock()
	ms := f.resumeMs
	nonce := f.nonce
	token := f.dataToken
	f.mu.Unlock()
	welcome := make([]byte, 32)
	welcome[0] = msgWelcome
	copy(welcome[1:17], token[:])
	binary.LittleEndian.PutUint32(welcome[20:24], uint32(ms))
	binary.LittleEndian.PutUint64(welcome[24:32], nonce)
	return conn.Write(ctx, websocket.MessageBinary, welcome)
}

func readJSONMessage(conn *websocket.Conn, ctx context.Context) ([]byte, error) {
	kind, data, err := conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	if kind != websocket.MessageText {
		return nil, errors.New("not text")
	}
	return data, nil
}

func writeJSONMessage(conn *websocket.Conn, ctx context.Context, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestClientReconnectResumesWithToken(t *testing.T) {
	f := newFakeRex(t)
	f.respond = func(method string, _ json.RawMessage) (any, *Error) {
		return map[string]any{"method": method}, nil
	}
	c := f.connect(t)
	if c.Hello.Client == nil || c.Hello.Client.Resumed {
		t.Fatalf("first welcome = %+v", c.Hello)
	}
	firstDone := c.Done()

	f.dropControl()
	select {
	case <-firstDone:
	case <-time.After(3 * time.Second):
		t.Fatal("client did not notice the dropped connection")
	}
	if _, _, err := c.Call(context.Background(), "session.list", nil); err == nil {
		t.Fatal("a call on the dropped connection succeeded")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Reconnect(ctx); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if c.Hello.Client == nil || !c.Hello.Client.Resumed {
		t.Fatalf("resumed welcome = %+v", c.Hello)
	}
	var raw json.RawMessage
	if _, _, err := c.Call(ctx, "session.list", nil); err != nil {
		t.Fatalf("call after reconnect: %v", err)
	}
	if err := c.CallInto(ctx, "session.view", map[string]any{"session_id": "s1"}, &raw); err != nil {
		t.Fatalf("call after reconnect: %v", err)
	}

	f.mu.Lock()
	hellos := append([]fakeHello(nil), f.hellos...)
	f.mu.Unlock()
	if len(hellos) != 2 {
		t.Fatalf("hellos = %+v, want 2", hellos)
	}
	if hellos[1].ReconnectToken != "token-1" || !hellos[1].Resumed {
		t.Fatalf("reconnect hello = %+v, want token-1 resumed", hellos[1])
	}
}

func TestClientReconnectRefusesAfterClose(t *testing.T) {
	f := newFakeRex(t)
	c := f.connect(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Reconnect(context.Background()); err == nil {
		t.Fatal("Reconnect succeeded after Close")
	}
}

func TestDataReadResumesAfterDrop(t *testing.T) {
	f := newFakeRex(t)
	f.mu.Lock()
	f.dataPayload = []byte("hello world")
	f.dataCut = len("hello ")
	f.mu.Unlock()
	c := f.connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := c.OpenData(ctx, "session:test", "block:test")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var got []byte
	for len(got) < len("hello world") {
		chunk, err := d.Read(ctx)
		if err != nil {
			t.Fatalf("Read after %q: %v", got, err)
		}
		got = append(got, chunk...)
	}
	if string(got) != "hello world" {
		t.Fatalf("read %q, want %q", got, "hello world")
	}
	if d.Received() != uint64(len("hello world")) {
		t.Fatalf("Received = %d", d.Received())
	}
	f.mu.Lock()
	resumes := append([]uint64(nil), f.resumes...)
	f.mu.Unlock()
	if len(resumes) != 1 || resumes[0] != uint64(len("hello ")) {
		t.Fatalf("resumes = %v, want [6]", resumes)
	}
}

func TestDataResumeGivesUpAfterReject(t *testing.T) {
	f := newFakeRex(t)
	f.mu.Lock()
	f.dataPayload = []byte("hello world")
	f.dataCut = len("hello ")
	f.mu.Unlock()
	c := f.connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := c.OpenData(ctx, "session:test", "block:test")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Read(ctx); err != nil {
		t.Fatal(err)
	}
	// Rotate the server's resume token, so the resume is rejected.
	f.mu.Lock()
	f.dataToken = [16]byte{99}
	f.mu.Unlock()
	if _, err := d.Read(ctx); err == nil {
		t.Fatal("Read succeeded after a rejected resume")
	} else {
		var rejected *RejectError
		if !errors.As(err, &rejected) || rejected.Reason != RejectBadTicket {
			t.Fatalf("Read error = %v, want RejectBadTicket", err)
		}
	}
}

// TestBackendReconnectsAndReloads drops the control connection under a live
// Backend and checks that it reconnects with the token, subscribes again, and
// reloads the model without leaving a load error behind.
func TestBackendReconnectsAndReloads(t *testing.T) {
	f := newFakeRex(t)
	var mu sync.Mutex
	listCalls, attachAllCalls := 0, 0
	window := map[string]any{
		"window_id": "w1", "label": "one", "focused_block_id": "b1",
		"layers": []any{map[string]any{
			"layer_id": "l1", "kind": "tiled",
			"blocks": []any{map[string]any{"block_id": "b1", "flavor": FlavorShell, "label": "shell"}},
		}},
	}
	f.respond = func(method string, _ json.RawMessage) (any, *Error) {
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "session.attach_all":
			attachAllCalls++
			return map[string]any{"sessions": []Session{{ID: "s1", Label: "one"}}}, nil
		case "session.list":
			listCalls++
			return map[string]any{"sessions": []Session{{ID: "s1", Label: "one"}}}, nil
		case "session.view":
			return map[string]any{
				"revision": 1, "session_id": "s1", "label": "one",
				"active_window_id": "w1", "windows": []any{window},
			}, nil
		case "com.superlogical.terminal.title":
			return map[string]any{"title": "shell"}, nil
		case "com.superlogical.terminal.pwd":
			return map[string]any{"pwd": "file://localhost/tmp"}, nil
		case "com.superlogical.terminal.program_status":
			return map[string]any{"records": []any{}}, nil
		}
		return map[string]any{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := Follow(ctx, f.config())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(b.Places()) != 1 || b.ActiveSpaceID() != "s1" {
		t.Fatalf("initial places = %+v, active %q", b.Places(), b.ActiveSpaceID())
	}
	mu.Lock()
	beforeList, beforeAttach := listCalls, attachAllCalls
	mu.Unlock()
	if beforeAttach < 1 {
		t.Fatalf("attach_all calls = %d, want at least 1", beforeAttach)
	}

	f.dropControl()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		lists, attaches := listCalls, attachAllCalls
		mu.Unlock()
		if lists > beforeList && attaches > beforeAttach && b.LoadError() == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("backend did not recover: list %d->%d, attach_all %d->%d, loadErr %v",
				beforeList, lists, beforeAttach, attaches, b.LoadError())
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.mu.Lock()
	hellos := append([]fakeHello(nil), f.hellos...)
	f.mu.Unlock()
	if len(hellos) < 2 || !hellos[1].Resumed || hellos[1].ReconnectToken != "token-1" {
		t.Fatalf("reconnect hellos = %+v", hellos)
	}
	if places := b.Places(); len(places) != 1 || len(places[0].Tabs) != 1 {
		t.Fatalf("places after reconnect = %+v", places)
	}
	if pane := b.FocusedPane(); pane.Pane != "b1" || pane.Cwd != "/tmp" {
		t.Fatalf("focused pane after reconnect = %+v", pane)
	}
}

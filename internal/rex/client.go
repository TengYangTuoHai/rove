// Package rex speaks to a Rex server (com.superlogical.rex) the way its own
// clients do: one control WebSocket for calls and events, and one data
// WebSocket per terminal whose output is shown.
//
// The protocol is the server's own, at /llms.txt on its endpoint, described
// there as API revision 31. Nothing here guesses at it: every message shape
// below is the one that page names.
package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// Protocol is the control subprotocol the server answers.
const Protocol = "rex.control.v1"

// APIRevision is the revision this package is written for. The server
// translates older revisions to and from their shapes, so a newer server
// keeps working.
const APIRevision = 31

// maxHello is what the server accepts for a hello, reconnect token included.
const maxHello = 512

// Error is a failed call: the server's kind, its message, and the HTTP status
// it maps to.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

func (e *Error) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Message
}

// Kind returns the error's stable code, such as "not_found" or "conflict",
// which is what a caller branches on.
func (e *Error) Kind() string { return e.Code }

// Config says which server to reach and who this client is.
type Config struct {
	// Endpoint is the server's address: a Unix socket path, a named pipe, or
	// a host and port for a server reached over the network. Empty uses the
	// running server's own socket.
	Endpoint string
	// Client describes this program in the server's client list.
	Client ClientInfo
}

// ClientInfo is what a hello says about the connecting program.
type ClientInfo struct {
	Kind     string `json:"kind,omitempty"`     // app, cli, agent or other
	Platform string `json:"platform,omitempty"` // macos, linux, windows…
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Label    string `json:"label,omitempty"`
}

// Welcome is the server's first message: what this connection may send, what
// its limits are, and the token that continues the client.
type Welcome struct {
	Type        string `json:"type"`
	Protocol    string `json:"protocol"`
	APIRevision int    `json:"api_revision"`
	Limits      struct {
		MaxMessageBytes int `json:"max_message_bytes"`
	} `json:"limits"`
	Client *struct {
		ID             string `json:"id"`
		ReconnectToken string `json:"reconnect_token"`
		Resumed        bool   `json:"resumed"`
	} `json:"client"`
	Features []string `json:"features"`
}

// Client is one connection to a Rex server. The connection can be restored
// after it drops with Reconnect, which continues the same server-side client
// when the server still remembers its reconnect token.
type Client struct {
	endpoint   string // the address its control and data connections reach
	clientInfo ClientInfo

	writeMu     sync.Mutex // one control message written at a time
	reconnectMu sync.Mutex // one reconnect attempt at a time

	mu         sync.Mutex
	conn       *websocket.Conn
	pending    map[string]chan response
	token      string // the newest reconnect token, for a later hello
	closed     bool   // the current connection is gone
	userClosed bool   // Close was called: Reconnect must not bring it back
	limit      int

	// OnEvent sees every event message's payload, whose own "type" names it.
	// Use SetHandlers when the handlers are installed after Connect.
	OnEvent func(payload json.RawMessage)
	// OnClose sees the connection end, with the reason the server gave.
	OnClose func(err error)

	Hello Welcome

	done   chan struct{} // closed when conn is lost; replaced by Reconnect
	nextID atomic.Uint64
}

// response is one answer to a request. A response's seq is the last event
// queued before the server started the request, which lets a caller tell the
// events a result already includes from those it does not.
type response struct {
	ID      string          `json:"id"`
	Seq     uint64          `json:"seq"`
	Payload json.RawMessage `json:"payload"`
	Error   *Error          `json:"error"`
}

// Connect opens the control connection and sends a hello.
func Connect(ctx context.Context, cfg Config) (*Client, error) {
	endpoint := cfg.Endpoint
	if endpoint == "" {
		var err error
		endpoint, err = DefaultEndpoint()
		if err != nil {
			return nil, err
		}
	}
	conn, err := dial(ctx, endpoint, "/api/control", Protocol)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(1 << 20)
	info := cfg.Client
	if info.Kind == "" {
		info.Kind = "other"
	}
	c := &Client{
		conn:       conn,
		endpoint:   endpoint,
		clientInfo: info,
		pending:    map[string]chan response{},
		done:       make(chan struct{}),
		limit:      1 << 20,
	}
	hello, err := exchangeHello(ctx, conn, info, "")
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "hello failed")
		return nil, err
	}
	c.installHello(hello)
	go c.readLoop(conn, c.done)
	return c, nil
}

// helloRequest is the first message a client sends on a control connection.
type helloRequest struct {
	Type           string      `json:"type"`
	APIRevision    int         `json:"api_revision"`
	ReconnectToken string      `json:"reconnect_token,omitempty"`
	Client         *ClientInfo `json:"client"`
}

// exchangeHello sends the hello and reads the welcome, which is always the
// server's first message. token is empty for a new client and the newest
// reconnect token when continuing one.
func exchangeHello(ctx context.Context, conn *websocket.Conn, info ClientInfo, token string) (Welcome, error) {
	hello := helloRequest{Type: "hello", APIRevision: APIRevision, ReconnectToken: token, Client: &info}
	body, err := json.Marshal(hello)
	if err != nil {
		return Welcome{}, err
	}
	// The server drops a hello over 512 bytes, and refuses to resume a client
	// whose token was compressed on the way out. A label is the only part
	// that can be dropped without changing who the client is.
	if len(body) >= maxHello {
		info.Label = ""
		hello.Client = &info
		if body, err = json.Marshal(hello); err != nil {
			return Welcome{}, err
		}
	}
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Write(writeCtx, websocket.MessageText, body); err != nil {
		return Welcome{}, fmt.Errorf("rex: hello: %w", err)
	}
	readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
	defer cancelRead()
	kind, msg, err := conn.Read(readCtx)
	if err != nil {
		return Welcome{}, fmt.Errorf("rex: welcome: %w", err)
	}
	if kind != websocket.MessageText {
		return Welcome{}, errors.New("rex: welcome was not text")
	}
	var welcome Welcome
	if err := json.Unmarshal(msg, &welcome); err != nil {
		return Welcome{}, fmt.Errorf("rex: welcome: %w", err)
	}
	if welcome.Type != "welcome" || welcome.Protocol != Protocol {
		return Welcome{}, fmt.Errorf("rex: server answered %q on %q", welcome.Type, welcome.Protocol)
	}
	return welcome, nil
}

// installHello records a handshake's result on the client. The caller holds
// no lock.
func (c *Client) installHello(welcome Welcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Hello = welcome
	if welcome.Limits.MaxMessageBytes > 0 {
		c.limit = welcome.Limits.MaxMessageBytes
	}
	if c.conn != nil {
		c.conn.SetReadLimit(int64(c.limit))
	}
	if welcome.Client != nil {
		c.token = welcome.Client.ReconnectToken
	}
}

// SetHandlers installs the event and close callbacks. It is safe to call
// after Connect, whose read loop is already running.
func (c *Client) SetHandlers(onEvent func(json.RawMessage), onClose func(error)) {
	c.mu.Lock()
	c.OnEvent, c.OnClose = onEvent, onClose
	c.mu.Unlock()
}

// message is one message the server sends: the welcome (already read), an
// answer to a request, or an event.
type message struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Seq     uint64          `json:"seq"`
	Payload json.RawMessage `json:"payload"`
	Error   *Error          `json:"error"`
}

func (c *Client) readLoop(conn *websocket.Conn, done chan struct{}) {
	for {
		kind, data, err := conn.Read(context.Background())
		if err != nil {
			c.lost(conn, done, err)
			return
		}
		if kind != websocket.MessageText {
			continue
		}
		var msg message
		if err := json.Unmarshal(data, &msg); err != nil {
			continue // a newer server may send what this one cannot read
		}
		switch msg.Type {
		case "response":
			c.mu.Lock()
			ch := c.pending[msg.ID]
			delete(c.pending, msg.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- response{ID: msg.ID, Seq: msg.Seq, Payload: msg.Payload, Error: msg.Error}
			}
		case "event", "welcome":
			// A resumed connection's welcome can follow an earlier one; pass
			// it to the event handler like any other server message.
			c.mu.Lock()
			onEvent := c.OnEvent
			c.mu.Unlock()
			if onEvent != nil {
				onEvent(msg.Payload)
			}
		}
	}
}

// lost marks one connection dead. A late error from a connection that has
// already been replaced is ignored.
func (c *Client) lost(conn *websocket.Conn, done chan struct{}, err error) {
	c.mu.Lock()
	if c.conn != conn || c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	pending := c.pending
	c.pending = map[string]chan response{}
	onClose := c.OnClose
	c.mu.Unlock()
	close(done)
	for _, ch := range pending {
		select {
		case ch <- response{Error: &Error{Code: "closed", Message: "lost the server"}}:
		default:
		}
	}
	if onClose != nil {
		onClose(err)
	}
}

// Reconnect opens a new control connection after the previous one dropped,
// sending the newest reconnect token so the server can continue the same
// client. When the token is no longer known the server starts a fresh client,
// which the caller discovers from Hello.Client.Resumed and session.attach_all.
func (c *Client) Reconnect(ctx context.Context) error {
	c.reconnectMu.Lock()
	defer c.reconnectMu.Unlock()

	c.mu.Lock()
	if c.userClosed {
		c.mu.Unlock()
		return errors.New("rex: closed by the app")
	}
	if !c.closed {
		c.mu.Unlock()
		return nil // another caller already restored it
	}
	endpoint, token, info, limit := c.endpoint, c.token, c.clientInfo, c.limit
	c.mu.Unlock()

	conn, err := dial(ctx, endpoint, "/api/control", Protocol)
	if err != nil {
		return err
	}
	conn.SetReadLimit(int64(limit))
	welcome, err := exchangeHello(ctx, conn, info, token)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "hello failed")
		return err
	}

	c.mu.Lock()
	if c.userClosed {
		c.mu.Unlock()
		_ = conn.Close(websocket.StatusNormalClosure, "closed by the app")
		return errors.New("rex: closed by the app")
	}
	done := make(chan struct{})
	c.conn = conn
	c.closed = false
	c.done = done
	c.pending = map[string]chan response{}
	c.Hello = welcome
	if welcome.Limits.MaxMessageBytes > 0 {
		c.limit = welcome.Limits.MaxMessageBytes
	}
	if welcome.Client != nil {
		c.token = welcome.Client.ReconnectToken
	}
	if c.limit > 0 {
		conn.SetReadLimit(int64(c.limit))
	}
	c.mu.Unlock()

	go c.readLoop(conn, done)
	return nil
}

// Done closes when the current connection is gone. After Reconnect it returns
// a fresh channel for the new connection.
func (c *Client) Done() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.done
}

// Endpoint is the server address this client connects to.
func (c *Client) Endpoint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.endpoint
}

// Call runs one method and waits for its answer, returning the result and the
// seq of the last event the result already includes.
func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, uint64, error) {
	id := fmt.Sprintf("%d", c.nextID.Add(1))
	req := struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		Method  string `json:"method"`
		Payload any    `json:"payload,omitempty"`
	}{Type: "request", ID: id, Method: method, Payload: params}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, err
	}
	ch := make(chan response, 1)
	c.mu.Lock()
	if c.closed || c.conn == nil {
		c.mu.Unlock()
		return nil, 0, errors.New("rex: lost the server")
	}
	conn, done := c.conn, c.done
	c.pending[id] = ch
	c.mu.Unlock()

	c.writeMu.Lock()
	err = conn.Write(ctx, websocket.MessageText, body)
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, 0, fmt.Errorf("rex: %s: %w", method, err)
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			return nil, r.Seq, r.Error
		}
		return r.Payload, r.Seq, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, 0, ctx.Err()
	case <-done:
		return nil, 0, errors.New("rex: lost the server")
	}
}

// CallInto runs one method and decodes its result into out.
func (c *Client) CallInto(ctx context.Context, method string, params, out any) error {
	raw, _, err := c.Call(ctx, method, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Close ends the connection for good. The server keeps the sessions it runs.
func (c *Client) Close() error {
	c.reconnectMu.Lock()
	c.mu.Lock()
	if c.userClosed {
		c.mu.Unlock()
		c.reconnectMu.Unlock()
		return nil
	}
	c.userClosed = true
	conn := c.conn
	wasOpen := !c.closed && conn != nil
	var done chan struct{}
	var pending map[string]chan response
	if wasOpen {
		c.closed = true
		done = c.done
		pending = c.pending
		c.pending = map[string]chan response{}
	}
	onClose := c.OnClose
	c.mu.Unlock()
	c.reconnectMu.Unlock()
	if wasOpen {
		close(done)
		for _, ch := range pending {
			select {
			case ch <- response{Error: &Error{Code: "closed", Message: "closed by the app"}}:
			default:
			}
		}
		if onClose != nil {
			onClose(errors.New("rex: closed by the app"))
		}
	}
	if conn != nil {
		return conn.Close(websocket.StatusNormalClosure, "")
	}
	return nil
}

// dial opens a WebSocket to the server at endpoint. Over a Unix socket or a
// named pipe any host name works in the URL, so the URL keeps localhost and
// the path names the endpoint: /api/control for calls and events, /api/data
// for one stream of a block's output.
func dial(ctx context.Context, endpoint, path, subprotocol string) (*websocket.Conn, error) {
	network, address := transportOf(endpoint)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	httpClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, address)
			},
		},
	}
	opts := &websocket.DialOptions{
		HTTPClient:   httpClient,
		Subprotocols: []string{subprotocol},
	}
	conn, resp, err := websocket.Dial(ctx, "ws://localhost"+path, opts)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			return nil, errors.New("rex: the server did not let this caller in")
		}
		return nil, fmt.Errorf("rex: dial %s%s: %w", endpoint, path, err)
	}
	return conn, nil
}

// transportOf names the socket an endpoint stands for: a Unix socket path, a
// Windows named pipe, or a host and port.
func transportOf(endpoint string) (network, address string) {
	if _, ok := splitHostPort(endpoint); ok {
		return "tcp", endpoint
	}
	return "unix", endpoint
}

func splitHostPort(endpoint string) (string, bool) {
	if host, port, err := net.SplitHostPort(endpoint); err == nil && host != "" && port != "" {
		return port, true
	}
	return "", false
}

// DefaultEndpoint is the address of the running local server. REX_SERVER
// names it in the environment of every terminal the server starts, as a URL
// such as unix:///run/user/1000/rex/server.sock or tcp://127.0.0.1:7123;
// without it, the socket is the one Rex.app's server listens on.
func DefaultEndpoint() (string, error) {
	if v := os.Getenv("REX_SERVER"); v != "" {
		return ParseEndpoint(v)
	}
	if v := os.Getenv("XDG_RUNTIME_DIR"); v != "" {
		path := filepath.Join(v, "rex", "server.sock")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("rex: no home folder to find the server in")
	}
	paths := []string{
		filepath.Join(home, "Library", "Application Support", "rex", "server.sock"),
		filepath.Join(home, ".local", "state", "rex", "server.sock"),
		filepath.Join(home, ".rex", "server.sock"),
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("rex: no server socket found; looked in %s", paths[0])
}

// ParseEndpoint reads the address a server names: a unix:// or tcp:// URL as
// REX_SERVER holds it, or a bare socket path as a person writes it.
func ParseEndpoint(v string) (string, error) {
	scheme, rest, ok := strings.Cut(v, "://")
	if !ok {
		return v, nil // a plain path or host:port
	}
	switch scheme {
	case "unix":
		path, err := url.PathUnescape(rest)
		if err != nil {
			return "", fmt.Errorf("rex: endpoint %q: %w", v, err)
		}
		return path, nil
	case "tcp", "http", "ws":
		return rest, nil
	}
	return "", fmt.Errorf("rex: endpoint %q has a scheme this package does not know", v)
}

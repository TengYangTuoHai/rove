package herdr

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rove/internal/core"
)

// TestMain doubles as the fake core the credit test runs: Connect starts the
// test binary with "connect", and the marker tells it to speak the framed
// protocol instead of running tests.
func TestMain(m *testing.M) {
	if os.Getenv("ROVE_TEST_FAKE_CORE") == "1" {
		fakeCore()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The lines the fake core sends, one event per frame.
var (
	fakeCreated = []byte(`{"jsonrpc":"2.0","method":"event","params":{"seq":1,"type":"created","terminal":"t1","data":{"address":"t1","state":"live","labels":{}}}}` + "\n")
	fakeStatus  = []byte(`{"jsonrpc":"2.0","method":"event","params":{"seq":2,"type":"status","terminal":"t1","data":{"status":{"state":"working","app":"fake"}}}}` + "\n")
)

// TestFollowReturnsEventCredit reads a fake core's event stream through the
// session and checks every consumed byte is credited back. The core grants the
// channel 1 MiB and sends nothing once it is spent, so a reader that never
// credits hears no events after a few minutes of use.
func TestFollowReturnsEventCredit(t *testing.T) {
	credits := filepath.Join(t.TempDir(), "credits")
	t.Setenv("ROVE_TEST_FAKE_CORE", "1")
	t.Setenv("ROVE_TEST_CREDITS", credits)

	cl, err := core.Connect(os.Args[0])
	if err != nil {
		t.Fatalf("fake core: %v", err)
	}
	t.Cleanup(cl.Close)
	ch := make(chan core.Stream, 16)
	cl.TakeStream(1, ch)
	s := &Session{Core: cl, subCh: 1, terminals: map[string]*Terminal{}, seen: map[string]int{}}
	go s.follow()

	want := []int{len(fakeCreated), len(fakeStatus)}
	got := waitCredits(t, credits, len(want))
	for i, n := range want {
		if got[i] != n {
			t.Fatalf("credit %d = %d bytes, want the %d-byte frame", i, got[i], n)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if term := s.Terminal("t1"); term != nil && term.Word() == "working" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("terminal after the credited events: %+v, want working", s.Terminal("t1"))
}

func waitCredits(t *testing.T, path string, n int) []int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil {
			var out []int
			for _, line := range strings.Fields(string(data)) {
				var size int
				if _, err := fmt.Sscan(line, &size); err == nil {
					out = append(out, size)
				}
			}
			if len(out) >= n {
				return out
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no %d credit frames within the deadline", n)
	return nil
}

// fakeCore answers the hello line, writes the two event frames, then records
// the credit frames the session returns until it has both.
func fakeCore() {
	in := bufio.NewReader(os.Stdin)
	if _, err := in.ReadBytes('\n'); err != nil {
		return
	}
	_, _ = os.Stdout.WriteString(`{"jsonrpc":"2.0","id":0,"result":{"framed":true}}` + "\n")
	writeFrame(1, core.FrameData, fakeCreated)
	writeFrame(1, core.FrameData, fakeStatus)

	out, err := os.OpenFile(os.Getenv("ROVE_TEST_CREDITS"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	defer out.Close()
	header := make([]byte, 9)
	for range 2 {
		if _, err := io.ReadFull(in, header); err != nil {
			return
		}
		channel := binary.LittleEndian.Uint32(header[0:4])
		kind := header[4]
		size := binary.LittleEndian.Uint32(header[5:9])
		payload := make([]byte, size)
		if _, err := io.ReadFull(in, payload); err != nil {
			return
		}
		if channel != 1 || kind != core.FrameCredit || size != 4 {
			continue
		}
		_, _ = fmt.Fprintf(out, "%d\n", binary.LittleEndian.Uint32(payload))
	}
}

func writeFrame(channel uint32, kind byte, payload []byte) {
	header := make([]byte, 9)
	binary.LittleEndian.PutUint32(header[0:4], channel)
	header[4] = kind
	binary.LittleEndian.PutUint32(header[5:9], uint32(len(payload)))
	_, _ = os.Stdout.Write(header)
	_, _ = os.Stdout.Write(payload)
}

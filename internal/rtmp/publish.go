package rtmp

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
)

// publishIdleTimeout - a publisher that sends nothing for this long is gone.
// A live camera sends audio or video many times a second.
var publishIdleTimeout = 30 * time.Second

// idleConn puts a read deadline on a publisher's socket, renewed on every
// read. It does nothing until armed, so a player (which is only written to)
// is never cut off by it.
type idleConn struct {
	net.Conn
	armed atomic.Bool
}

func (c *idleConn) arm() { c.armed.Store(true) }

func (c *idleConn) Read(p []byte) (int, error) {
	if c.armed.Load() {
		_ = c.Conn.SetReadDeadline(time.Now().Add(publishIdleTimeout))
	}
	return c.Conn.Read(p)
}

var (
	publishMu  sync.Mutex
	publishers = map[string]net.Conn{} // stream name -> its current publisher
	dynamic    = map[string]bool{}     // streams opened by a signed key
)

// openPublishStream returns the stream a publish to name goes to: a declared
// one, or one opened by a signed key (see publish_key.go).
func openPublishStream(name string) (*streams.Stream, error) {
	publishMu.Lock()
	defer publishMu.Unlock()

	if stream := streams.Get(name); stream != nil {
		return stream, nil
	}

	if !validPublishKey(publishSecret, name) {
		return nil, errors.New("stream not found: " + name)
	}

	stream, err := streams.New(name)
	if err != nil {
		return nil, err
	}
	dynamic[name] = true
	return stream, nil
}

// enter makes conn the publisher of name and closes the one it replaces.
func enter(name string, conn net.Conn) {
	publishMu.Lock()
	old := publishers[name]
	publishers[name] = conn
	publishMu.Unlock()

	if old != nil {
		_ = old.Close()
	}
}

// leave is the end of conn's publish. When it was still the current one, a
// stream that a signed key opened goes away with it, so that the keys of
// removed cameras do not pile up; a replaced publisher leaves everything to
// its successor.
func leave(name string, conn net.Conn, stream *streams.Stream) {
	publishMu.Lock()
	defer publishMu.Unlock()

	if publishers[name] != conn {
		return
	}
	delete(publishers, name)

	if dynamic[name] {
		delete(dynamic, name)
		if streams.Get(name) == stream {
			streams.Delete(name)
		}
	}
}

package rtmp

import (
	"net"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/stretchr/testify/require"
)

func withSecret(t *testing.T, secret string) {
	old := publishSecret
	publishSecret = secret
	t.Cleanup(func() { publishSecret = old })
}

func TestOpenPublishStream(t *testing.T) {
	withSecret(t, "s3cret")

	// unsigned and undeclared: refused, and nothing is created
	_, err := openPublishStream("nope")
	require.ErrorContains(t, err, "stream not found")
	require.Nil(t, streams.Get("nope"))

	// declared: used as is, never marked dynamic
	declared, err := streams.New("declared")
	require.NoError(t, err)
	t.Cleanup(func() { streams.Delete("declared") })
	got, err := openPublishStream("declared")
	require.NoError(t, err)
	require.Same(t, declared, got)
	require.False(t, dynamic["declared"])

	// signed: opened on the fly
	key := PublishKey("s3cret", "cam-1")
	stream, err := openPublishStream(key)
	require.NoError(t, err)
	require.Same(t, stream, streams.Get(key))
	require.True(t, dynamic[key])

	// no secret: a well-formed key opens nothing
	streams.Delete(key)
	delete(dynamic, key)
	publishSecret = ""
	_, err = openPublishStream(key)
	require.Error(t, err)
}

func TestLatestPublisherWinsAndDynamicStreamGoesWithIt(t *testing.T) {
	withSecret(t, "s3cret")
	key := PublishKey("s3cret", "cam-2")

	stream, err := openPublishStream(key)
	require.NoError(t, err)

	first, firstPeer := net.Pipe()
	defer firstPeer.Close()
	enter(key, first)

	// the camera comes back on a new connection: the old one is closed
	again, err := openPublishStream(key)
	require.NoError(t, err)
	require.Same(t, stream, again)
	second, secondPeer := net.Pipe()
	defer secondPeer.Close()
	enter(key, second)

	_, err = first.Read(make([]byte, 1))
	require.Error(t, err, "the replaced publisher's socket is closed")

	// the replaced one ending must not take the stream from its successor
	leave(key, first, stream)
	require.Same(t, stream, streams.Get(key))

	leave(key, second, stream)
	require.Nil(t, streams.Get(key), "a signed key's stream goes when its publisher leaves")
	require.False(t, dynamic[key])
}

func TestDeclaredStreamSurvivesItsPublisher(t *testing.T) {
	stream, err := streams.New("declared-2")
	require.NoError(t, err)
	t.Cleanup(func() { streams.Delete("declared-2") })

	conn, peer := net.Pipe()
	defer peer.Close()
	enter("declared-2", conn)
	leave("declared-2", conn, stream)
	require.Same(t, stream, streams.Get("declared-2"))
}

func TestIdleConnOnlyWhenArmed(t *testing.T) {
	old := publishIdleTimeout
	publishIdleTimeout = 50 * time.Millisecond
	t.Cleanup(func() { publishIdleTimeout = old })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()
	go func() {
		c, _ := ln.Accept()
		if c != nil {
			defer c.Close()
			time.Sleep(time.Second) // a silent peer
		}
	}()

	raw, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	defer raw.Close()

	conn := &idleConn{Conn: raw}
	conn.arm()

	started := time.Now()
	_, err = conn.Read(make([]byte, 1))
	require.Error(t, err)
	require.Less(t, time.Since(started), 500*time.Millisecond, "a silent publisher is given up on")
}

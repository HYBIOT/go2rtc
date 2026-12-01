package flv

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/stretchr/testify/require"
)

// avcC of an 800x448 High profile stream: one SPS, one PPS.
var testAVCConfig = []byte{
	0x01, 0x64, 0x00, 0x1e, 0xff,
	0xe1, 0x00, 0x04, 0x67, 0x64, 0x00, 0x1e,
	0x01, 0x00, 0x04, 0x68, 0xee, 0x3c, 0x80,
}

func flvTag(tagType byte, timeMS uint32, payload []byte) []byte {
	b := make([]byte, 4+11+len(payload))
	b[4] = tagType
	b[5], b[6], b[7] = byte(len(payload)>>16), byte(len(payload)>>8), byte(len(payload))
	b[8], b[9], b[10], b[11] = byte(timeMS>>16), byte(timeMS>>8), byte(timeMS), byte(timeMS>>24)
	copy(b[4+11:], payload)
	return b
}

var (
	tagInterFrame = flvTag(TagVideo, 0, []byte{0x27, PacketTypeAVCNALU, 0, 0, 0, 0, 0, 0, 1, 0x41})
	tagAVCHeader  = flvTag(TagVideo, 0, append([]byte{0x17, PacketTypeAVCHeader, 0, 0, 0}, testAVCConfig...))
	tagPCMA       = flvTag(TagAudio, 0, []byte{CodecPCMA<<4 | 0b0010, 0xd5, 0xd5, 0xd5, 0xd5})
	tagAACOther   = flvTag(TagAudio, 0, []byte{2<<4 | 0b1110, 0x00, 0x00}) // MP3: not supported
)

// slowTags hands out one tag per Read call, `gap` apart, like a live publisher.
type slowTags struct {
	head []byte
	tags [][]byte
	gap  time.Duration
}

func (s *slowTags) Read(p []byte) (int, error) {
	if len(s.head) > 0 {
		n := copy(p, s.head)
		s.head = s.head[n:]
		return n, nil
	}
	if len(s.tags) == 0 {
		return 0, io.EOF
	}
	time.Sleep(s.gap)
	n := copy(p, s.tags[0])
	if n < len(s.tags[0]) {
		s.tags[0] = s.tags[0][n:]
	} else {
		s.tags = s.tags[1:]
	}
	return n, nil
}

var flvHeader = []byte{'F', 'L', 'V', 1, 0, 0, 0, 0, 9}

func withProbeTimeouts(t *testing.T, base, video time.Duration) {
	oldBase, oldVideo := probeTimeout, probeVideoTimeout
	probeTimeout, probeVideoTimeout = base, video
	t.Cleanup(func() { probeTimeout, probeVideoTimeout = oldBase, oldVideo })
}

func mediaNames(prod *Producer) []string {
	var names []string
	for _, m := range prod.Medias {
		names = append(names, m.Kind+":"+m.Codecs[0].Name)
	}
	return names
}

// The header comes with the next keyframe, later than probeTimeout: the probe
// keeps waiting because video tags are arriving. Red before the fix (no media).
func TestProbeWaitsForLateVideoHeader(t *testing.T) {
	withProbeTimeouts(t, 40*time.Millisecond, 2*time.Second)

	var tags [][]byte
	for i := 0; i < 12; i++ { // 12 x 10 ms = 120 ms of inter frames, 3x probeTimeout
		tags = append(tags, tagInterFrame)
	}
	tags = append(tags, tagAVCHeader, tagInterFrame)

	prod, err := Open(&slowTags{head: bytes.Clone(flvHeader), tags: tags, gap: 10 * time.Millisecond})
	require.NoError(t, err)
	require.Equal(t, []string{core.KindVideo + ":" + core.CodecH264}, mediaNames(prod))
}

// The longer wait is bounded: a publisher that never sends a header is given up on.
func TestProbeVideoWaitIsBounded(t *testing.T) {
	withProbeTimeouts(t, 20*time.Millisecond, 80*time.Millisecond)

	var tags [][]byte
	for i := 0; i < 100; i++ {
		tags = append(tags, tagInterFrame)
	}

	started := time.Now()
	prod, err := Open(&slowTags{head: bytes.Clone(flvHeader), tags: tags, gap: 10 * time.Millisecond})
	require.NoError(t, err)
	require.Empty(t, prod.Medias)
	require.Less(t, time.Since(started), time.Second)
}

// No video tag at all: the probe ends at probeTimeout, not at the video one.
func TestProbeWithoutVideoEndsAtBaseTimeout(t *testing.T) {
	withProbeTimeouts(t, 40*time.Millisecond, 5*time.Second)

	var tags [][]byte
	for i := 0; i < 100; i++ {
		tags = append(tags, tagAACOther)
	}

	started := time.Now()
	prod, err := Open(&slowTags{head: bytes.Clone(flvHeader), tags: tags, gap: 10 * time.Millisecond})
	require.NoError(t, err)
	require.Empty(t, prod.Medias)
	require.Less(t, time.Since(started), time.Second)
}

// G.711 A-law is announced as a media (it has no header tag) and the probe ends
// as soon as both are known. Red before the fix (video only).
func TestProbeFindsG711Audio(t *testing.T) {
	withProbeTimeouts(t, 2*time.Second, 2*time.Second)

	tags := [][]byte{tagPCMA, tagAVCHeader, tagInterFrame}

	started := time.Now()
	prod, err := Open(&slowTags{head: bytes.Clone(flvHeader), tags: tags, gap: time.Millisecond})
	require.NoError(t, err)
	require.ElementsMatch(t,
		[]string{core.KindAudio + ":" + core.CodecPCMA, core.KindVideo + ":" + core.CodecH264},
		mediaNames(prod))
	require.Equal(t, uint32(8000), prod.Medias[0].Codecs[0].ClockRate)
	require.Less(t, time.Since(started), time.Second)
}

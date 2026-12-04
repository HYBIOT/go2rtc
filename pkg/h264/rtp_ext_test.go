package h264

import (
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/pion/rtp"
)

// Some cameras (Dahua ANPR seen in the field) send an ONVIF RTP header
// extension (profile 0xABAC) on keyframe packets. mp4.Muxer reads
// ExtensionProfile as the composition time offset, so it must not leak
// out of the depayloader.
func TestRTPDepayDropsHeaderExtension(t *testing.T) {
	codec := &core.Codec{Name: core.CodecH264, ClockRate: 90000}
	var got *rtp.Packet
	depay := RTPDepay(codec, func(p *core.Packet) { got = p })

	idr := []byte{0x65, 0x88, 0x84, 0x00, 0x10} // single NAL unit, IDR
	depay(&rtp.Packet{
		Header: rtp.Header{
			Version: 2, Marker: true, Timestamp: 1000,
			Extension: true, ExtensionProfile: 0xABAC,
		},
		Payload: idr,
	})

	if got == nil {
		t.Fatal("no packet out of depayloader")
	}
	if got.ExtensionProfile != 0 || got.Extension || got.Extensions != nil {
		t.Fatalf("header extension leaked: profile=%#x ext=%v", got.ExtensionProfile, got.Extension)
	}
	if got.Timestamp != 1000 {
		t.Fatalf("timestamp changed: %d", got.Timestamp)
	}
}

package audiodetect

import (
	"bytes"
	"testing"

	"github.com/h2non/filetype"
)

func pad(b ...byte) []byte { return append(b, bytes.Repeat([]byte{0}, 508)...) }

// The first bytes of the real WhatsApp audio uploads on the site (25.10 recognised, 20.10 and 27.10 were "unknown").
func TestDetectRealMp3Headers(t *testing.T) {
	for name, head := range map[string][]byte{
		"FF FB 94 64 (was recognised)":    pad(0xFF, 0xFB, 0x94, 0x64),
		"FF FA 93 44 (MPEG1 L3 with CRC)": pad(0xFF, 0xFA, 0x93, 0x44),
		"FF F2 88 C4 (MPEG2 L3 with CRC)": pad(0xFF, 0xF2, 0x88, 0xC4),
		"FF F3 A0 00 (MPEG2 L3)":          pad(0xFF, 0xF3, 0xA0, 0x00),
		"FF E3 18 C4 (MPEG2.5 L3)":        pad(0xFF, 0xE3, 0x18, 0xC4),
		"ID3 tag":                         pad('I', 'D', '3', 3, 0),
	} {
		got := Detect(head)
		if got.MIME.Type != "audio" || got.MIME.Value != "audio/mpeg" {
			t.Errorf("%s: got type %q mime %q, want audio / audio/mpeg", name, got.MIME.Type, got.MIME.Value)
		}
	}
}

func TestDetectLeavesOthersAlone(t *testing.T) {
	jpeg := pad(0xFF, 0xD8, 0xFF, 0xE0)
	if got := Detect(jpeg); got.MIME.Type != "image" {
		t.Errorf("jpeg: got %q", got.MIME.Type)
	}
	for name, head := range map[string][]byte{
		"reserved version":     pad(0xFF, 0xEB, 0x94, 0x64),
		"reserved layer":       pad(0xFF, 0xF8, 0x94, 0x64),
		"invalid bitrate":      pad(0xFF, 0xFA, 0xF4, 0x64),
		"reserved sample rate": pad(0xFF, 0xFA, 0x9C, 0x64),
		"only FF FF":           pad(0xFF, 0xFF, 0xFF, 0xFF),
		"too short":            {0xFF, 0xFB},
		"empty":                {},
		"plain text":           []byte("hello world, this is not audio"),
	} {
		if got := Detect(head); got != filetype.Unknown {
			t.Errorf("%s: got %q %q, want unknown", name, got.MIME.Type, got.MIME.Value)
		}
	}
}

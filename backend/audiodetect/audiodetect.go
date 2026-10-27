// Package audiodetect classifies an uploaded file by its first bytes: github.com/h2non/filetype, plus the MPEG audio headers it does not know.
// It has no Redis or HTTP code and is tested alone.
package audiodetect

import (
	"github.com/h2non/filetype"
	"github.com/h2non/filetype/types"
)

// looksLikeMpegAudio: the first bytes are a valid MPEG audio frame header (MP3 / MP2 without an ID3 tag).
// h2non/filetype knows only FF FB (and an ID3 tag). The other valid headers (FF FA, FF F3, FF F2, FF E3, FF E2 ...: MPEG 1/2/2.5,
// layer III, with or without CRC) came back as "unknown": the upload got an empty type and the bridge made a plain download link
// instead of an audio player (WhatsApp audio, messages 717 and 1349).
func looksLikeMpegAudio(head []byte) bool {
	if len(head) < 4 || head[0] != 0xFF || head[1]&0xE0 != 0xE0 {
		return false
	}
	version := (head[1] >> 3) & 3 // 1 = reserved
	layer := (head[1] >> 1) & 3   // 0 = reserved
	bitrate := head[2] >> 4       // 15 = invalid
	sample := (head[2] >> 2) & 3  // 3 = reserved
	return version != 1 && layer != 0 && bitrate != 0x0F && sample != 3
}

// Detect is filetype.Match plus the MPEG audio headers above. Unknown stays unknown for everything else.
func Detect(head []byte) types.Type {
	t, _ := filetype.Match(head)
	if t == filetype.Unknown && looksLikeMpegAudio(head) {
		return types.NewType("mp3", "audio/mpeg")
	}
	return t
}

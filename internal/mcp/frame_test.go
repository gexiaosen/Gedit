package mcp

import (
	"bytes"
	"errors"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var buf bytes.Buffer
	if err := WriteFrame(&buf, payload); err != nil {
		t.Fatal(err)
	}
	dec := NewDecoder(MaxFrameSize)
	frames, err := dec.Feed(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || !bytes.Equal(frames[0], payload) {
		t.Fatalf("frames = %q", frames)
	}
}

// TestDecoderFragmented feeds one frame one byte at a time; the decoder must
// reassemble it regardless of how the read splits the stream.
func TestDecoderFragmented(t *testing.T) {
	payload := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	var buf bytes.Buffer
	if err := WriteFrame(&buf, payload); err != nil {
		t.Fatal(err)
	}
	dec := NewDecoder(MaxFrameSize)
	var frames [][]byte
	for _, b := range buf.Bytes() {
		got, err := dec.Feed([]byte{b})
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, got...)
	}
	if len(frames) != 1 || !bytes.Equal(frames[0], payload) {
		t.Fatalf("frames = %q", frames)
	}
}

// TestDecoderHalfPacket keeps the first Feed below the frame length; no frame
// may be emitted until the rest arrives.
func TestDecoderHalfPacket(t *testing.T) {
	payload := []byte(`{"id":7,"result":{"ok":true}}`)
	var buf bytes.Buffer
	if err := WriteFrame(&buf, payload); err != nil {
		t.Fatal(err)
	}
	all := buf.Bytes()
	half := len(all) / 2

	dec := NewDecoder(MaxFrameSize)
	frames, err := dec.Feed(all[:half])
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 0 {
		t.Fatalf("partial frame emitted early: %q", frames)
	}
	frames, err = dec.Feed(all[half:])
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || !bytes.Equal(frames[0], payload) {
		t.Fatalf("frames = %q", frames)
	}
}

// TestDecoderTwoFramesInOneFeed checks frames are split when a single read
// carries several messages.
func TestDecoderTwoFramesInOneFeed(t *testing.T) {
	p1 := []byte(`{"id":1}`)
	p2 := []byte(`{"id":2}`)
	var buf bytes.Buffer
	_ = WriteFrame(&buf, p1)
	_ = WriteFrame(&buf, p2)

	dec := NewDecoder(MaxFrameSize)
	frames, err := dec.Feed(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || !bytes.Equal(frames[0], p1) || !bytes.Equal(frames[1], p2) {
		t.Fatalf("frames = %q", frames)
	}
}

func TestDecoderOversizedFrame(t *testing.T) {
	// Declare a 1 KiB body on a 16-byte limit; the decoder must reject it
	// instead of buffering the whole payload.
	header := []byte("Content-Length: 1024\r\n\r\n")
	dec := NewDecoder(16)
	_, err := dec.Feed(header)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("err = %v, want ErrFrameTooLarge", err)
	}
}

func TestDecoderBadHeader(t *testing.T) {
	dec := NewDecoder(MaxFrameSize)
	_, err := dec.Feed([]byte("Not-A-Header: x\r\n\r\n{}"))
	if !errors.Is(err, ErrBadFrame) {
		t.Fatalf("err = %v, want ErrBadFrame", err)
	}
}

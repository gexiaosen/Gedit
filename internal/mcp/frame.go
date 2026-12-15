package mcp

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// MaxFrameSize caps the decoded payload of one MCP stdio message. A hostile
// or broken server must not be able to grow the client's memory without
// bound; frames over the limit abort the connection.
const MaxFrameSize = 4 << 20 // 4 MiB

// ErrFrameTooLarge means a frame declared more bytes than MaxFrameSize.
var ErrFrameTooLarge = errors.New("mcp: frame exceeds size limit")

// ErrBadFrame means the header is malformed (missing Content-Length, non
// numeric length, or an unsupported header).
var ErrBadFrame = errors.New("mcp: malformed frame header")

// WriteFrame serializes payload as one LSP/MCP stdio frame: a
// `Content-Length: N` header followed by a blank line and the raw JSON body.
func WriteFrame(w io.Writer, payload []byte) error {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	if _, err := io.WriteString(w, header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// Decoder accumulates bytes read from a stream and yields complete frames.
// Bytes of an incomplete frame stay buffered until the rest arrives; the
// decoder works for both split writes and oversized chunk reads.
type Decoder struct {
	buf []byte
	max int
}

// NewDecoder returns a decoder that rejects frames larger than max bytes.
// A non-positive max falls back to MaxFrameSize.
func NewDecoder(max int) *Decoder {
	if max <= 0 {
		max = MaxFrameSize
	}
	return &Decoder{max: max}
}

// Feed appends data and returns every complete frame available. Leftover
// bytes belonging to a partial frame are kept for the next Feed. A frame
// over the limit returns ErrFrameTooLarge and the partial frame is dropped.
func (d *Decoder) Feed(data []byte) ([][]byte, error) {
	d.buf = append(d.buf, data...)
	var frames [][]byte
	for {
		frame, consumed, err := d.nextFrame()
		if err != nil {
			d.buf = nil
			return frames, err
		}
		if consumed == 0 {
			break
		}
		d.buf = d.buf[consumed:]
		frames = append(frames, frame)
	}
	return frames, nil
}

// nextFrame parses one frame from the buffer. consumed is the number of
// buffer bytes the frame occupied; it is 0 when the buffer holds a partial
// frame and more data is needed.
func (d *Decoder) nextFrame() ([]byte, int, error) {
	sep := bytes.Index(d.buf, []byte("\r\n\r\n"))
	if sep < 0 {
		return nil, 0, nil
	}
	header := string(d.buf[:sep])
	length, ok := parseContentLength(header)
	if !ok {
		return nil, 0, ErrBadFrame
	}
	if length > d.max {
		return nil, 0, ErrFrameTooLarge
	}
	total := sep + 4 + length
	if len(d.buf) < total {
		return nil, 0, nil
	}
	body := make([]byte, length)
	copy(body, d.buf[sep+4:total])
	return body, total, nil
}

// parseContentLength reads the Content-Length header from a raw header block.
// MCP stdio uses the same header set as LSP; only Content-Length is required.
func parseContentLength(header string) (int, bool) {
	length := -1
	for _, line := range strings.Split(header, "\r\n") {
		col := strings.Index(line, ":")
		if col < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:col]))
		val := strings.TrimSpace(line[col+1:])
		if key == "content-length" {
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return 0, false
			}
			length = n
		}
	}
	return length, length >= 0
}

// ReadFrame reads one complete frame from r. It is a convenience wrapper
// around Decoder for callers that own a blocking reader.
func ReadFrame(r io.Reader, max int) ([]byte, error) {
	dec := NewDecoder(max)
	br := bufio.NewReader(r)
	buf := make([]byte, 4096)
	for {
		n, err := br.Read(buf)
		if n > 0 {
			frames, ferr := dec.Feed(buf[:n])
			if ferr != nil {
				return nil, ferr
			}
			if len(frames) > 0 {
				return frames[0], nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
	}
}

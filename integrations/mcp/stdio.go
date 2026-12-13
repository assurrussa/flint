package flintmcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The SDK decoder can buffer part of the next frame before resetting its
// budget. Bound each physical line before returning any of it to the SDK.
type stdioInput struct {
	io.Closer
	lines *bufio.Reader
	frame []byte
}

type stdioOutput struct{ io.Writer }

// The process owns stdout, as it does for the SDK's StdioTransport.
func (stdioOutput) Close() error { return nil }

func stdioTransport(input io.ReadCloser, output io.Writer) *mcp.IOTransport {
	const lineBuffer = maxInput + 2 // Allow LF or CRLF in addition to the JSON.
	return &mcp.IOTransport{
		Reader:        &stdioInput{Closer: input, lines: bufio.NewReaderSize(input, lineBuffer)},
		Writer:        stdioOutput{output},
		MaxLineLength: lineBuffer,
	}
}

func (r *stdioInput) Read(p []byte) (int, error) {
	if len(r.frame) == 0 {
		line, err := r.lines.ReadSlice('\n')
		if err != nil && (!errors.Is(err, io.EOF) || len(line) == 0) {
			return 0, err
		}
		body := bytes.TrimSuffix(line, []byte("\n"))
		if len(body) < len(line) {
			body = bytes.TrimSuffix(body, []byte("\r"))
		}
		if len(body) > maxInput || !json.Valid(body) {
			return 0, errors.New("flint: invalid MCP input line")
		}
		r.frame = line
	}
	n := copy(p, r.frame)
	r.frame = r.frame[n:]
	return n, nil
}

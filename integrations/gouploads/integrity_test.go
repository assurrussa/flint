package gouploads //nolint:testpackage // Verifies the private spool verifier.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/assurrussa/gouploads/host"
)

type fixtureUpload struct{ *bytes.Reader }

func (fixtureUpload) Close() error { return nil }

func TestVerifyCompletedVideoUsesActualBytes(t *testing.T) {
	raw, err := os.ReadFile("testdata/clip.mp4.b64")
	if err != nil {
		t.Fatal(err)
	}
	body, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	block := sha256.Sum256(body)
	fingerprint := sha256.Sum256(block[:])
	verify := func(body []byte, fingerprint string) error {
		return verifyCompleted(t.Context(), host.TusCompleteResult{
			Reader: fixtureUpload{bytes.NewReader(body)}, Size: int64(len(body)), MimeType: mimeMP4,
		}, fingerprint)
	}
	if err := verify(body, hex.EncodeToString(fingerprint[:])); err != nil {
		t.Fatal(err)
	}
	if err := verify([]byte("plain text named clip.mp4"), ""); !errors.Is(err, errInvalidUploadContent) {
		t.Fatalf("non-MP4 accepted: %v", err)
	}
	if err := verify(append(bytes.Clone(body), 0), ""); !errors.Is(err, errInvalidUploadContent) {
		t.Fatalf("incomplete trailing box accepted: %v", err)
	}
	var emptyMovie []byte
	budget := 10_000
	scanMP4(bytes.NewReader(body), 0, int64(len(body)), &budget, func(box mp4Box) bool {
		if box.kind == "ftyp" || box.kind == "moov" {
			emptyMovie = binary.BigEndian.AppendUint32(emptyMovie, uint32(box.end-box.start+8))
			emptyMovie = append(emptyMovie, box.kind...)
			emptyMovie = append(emptyMovie, body[box.start:box.end]...)
		}
		return false
	})
	if err := verify(emptyMovie, ""); !errors.Is(err, errInvalidUploadContent) {
		t.Fatalf("video headers without media data accepted: %v", err)
	}
	changed := bytes.Clone(body)
	changed[len(changed)-1] ^= 1
	if err := verify(changed, hex.EncodeToString(fingerprint[:])); !errors.Is(err, errInvalidUploadContent) {
		t.Fatalf("modified bytes accepted: %v", err)
	}
}

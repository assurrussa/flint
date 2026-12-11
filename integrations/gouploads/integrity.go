package gouploads

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"

	"github.com/assurrussa/gouploads/host"
)

const fingerprintMetadata = "flint_fingerprint_v1"

var errInvalidUploadContent = errors.New("invalid upload content")

type verifiedTusStore struct{ host.TusStore }

func (s verifiedTusStore) Create(ctx context.Context, in host.TusCreateRequest) (host.TusSession, error) {
	if digest, _ := ctx.Value(uploadFingerprintKey{}).(string); digest != "" {
		in.Metadata = maps.Clone(in.Metadata)
		if in.Metadata == nil {
			in.Metadata = make(map[string]string)
		}
		in.Metadata[fingerprintMetadata] = digest
	}
	return s.TusStore.Create(ctx, in)
}

func (s verifiedTusStore) Get(ctx context.Context, id string) (host.TusSession, error) {
	session, err := s.TusStore.Get(ctx, id)
	if err != nil {
		return session, err
	}
	digest, _ := ctx.Value(uploadFingerprintKey{}).(string)
	if expected := session.Metadata[fingerprintMetadata]; digest != "" && expected != "" && digest != expected {
		return host.TusSession{}, host.ErrTusNotFound
	}
	return session, nil
}

func (s verifiedTusStore) ReadPrefix(ctx context.Context, id string, offset int64) ([]byte, error) {
	prefix, ok := s.TusStore.(interface {
		ReadPrefix(ctx context.Context, id string, offset int64) ([]byte, error)
	})
	if !ok {
		return nil, errors.New("upload spool cannot read its validated prefix")
	}
	return prefix.ReadPrefix(ctx, id, offset)
}

func (s verifiedTusStore) Complete(ctx context.Context, id string) (host.TusCompleteResult, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return host.TusCompleteResult{}, err
	}
	result, err := s.TusStore.Complete(ctx, id)
	if err != nil {
		return result, err
	}
	if result.Reader == nil {
		return host.TusCompleteResult{}, errors.New("resumable uploads require a local spool reader")
	}
	if err := verifyCompleted(ctx, result, session.Metadata[fingerprintMetadata]); err != nil {
		return host.TusCompleteResult{}, errors.Join(err, result.Reader.Close())
	}
	return result, nil
}

func verifyCompleted(ctx context.Context, result host.TusCompleteResult, expected string) error {
	source, ok := result.Reader.(io.ReaderAt)
	if !ok {
		return errors.New("resumable uploads require a seekable local spool reader")
	}
	if result.MimeType == "video/mp4" && !mp4Video(source, result.Size) {
		return fmt.Errorf("%w: expected an MP4 video", errInvalidUploadContent)
	}
	if expected == "" {
		return nil
	}
	digest, err := uploadDigest(ctx, io.NewSectionReader(source, 0, result.Size), result.Size)
	if err != nil {
		return err
	}
	if digest != expected {
		return fmt.Errorf("%w: source file fingerprint mismatch", errInvalidUploadContent)
	}
	return nil
}

func uploadDigest(ctx context.Context, input io.Reader, size int64) (string, error) {
	hash := sha256.New()
	block := make([]byte, min(size, 1<<20))
	for remaining := size; remaining > 0; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		length := min(remaining, int64(len(block)))
		if _, err := io.ReadFull(input, block[:length]); err != nil {
			return "", err
		}
		digest := sha256.Sum256(block[:length])
		_, _ = hash.Write(digest[:])
		remaining -= length
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// A legacy session has no full fingerprint. Prove the exact prefix returned
// by the authorized HEAD. Existing bytes are append-only at that offset.
func legacyUploadPrefix(ctx context.Context, store host.TusStore, spool string, id string, offset int64) (string, error) {
	session, err := store.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if session.ID != id || session.Metadata[fingerprintMetadata] != "" || offset > session.Offset {
		return "", host.ErrTusNotFound
	}
	absolute, err := filepath.Abs(spool)
	if err != nil {
		return "", err
	}
	name, err := filepath.Rel(absolute, session.Path)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return uploadDigest(ctx, file, offset)
}

type mp4Box struct {
	kind       string
	start, end int64
}

func scanMP4(source io.ReaderAt, start, end int64, budget *int, visit func(mp4Box) bool) bool {
	for offset := start; offset <= end-8 && *budget > 0; {
		*budget--
		var header [16]byte
		if _, err := source.ReadAt(header[:8], offset); err != nil {
			return false
		}
		length := int64(binary.BigEndian.Uint32(header[:4]))
		headerSize := int64(8)
		switch length {
		case 0:
			length = end - offset
		case 1:
			if offset > end-16 {
				return false
			}
			if _, err := source.ReadAt(header[8:], offset+8); err != nil {
				return false
			}
			extended := binary.BigEndian.Uint64(header[8:])
			if extended > uint64(end-offset) {
				return false
			}
			length, headerSize = int64(extended), 16
		}
		if length < headerSize || length > end-offset {
			return false
		}
		if visit(mp4Box{kind: string(header[4:8]), start: offset + headerSize, end: offset + length}) {
			return true
		}
		offset += length
	}
	return false
}

func mp4Video(source io.ReaderAt, size int64) bool {
	budget := 10_000
	var hasType, hasData, hasVideo bool
	return scanMP4(source, 0, size, &budget, func(box mp4Box) bool {
		switch box.kind {
		case "ftyp":
			hasType = box.end-box.start >= 8
		case "mdat":
			hasData = hasData || box.end > box.start
		case "moov":
			hasVideo = hasVideo || hasMP4VideoTrack(source, box, &budget)
		}
		return box.end == size && hasType && hasData && hasVideo
	})
}

func hasMP4VideoTrack(source io.ReaderAt, movie mp4Box, budget *int) bool {
	return scanMP4(source, movie.start, movie.end, budget, func(track mp4Box) bool {
		return track.kind == "trak" && scanMP4(source, track.start, track.end, budget, func(media mp4Box) bool {
			return media.kind == "mdia" && scanMP4(source, media.start, media.end, budget, func(handler mp4Box) bool {
				if handler.kind != "hdlr" || handler.end-handler.start < 12 {
					return false
				}
				var kind [4]byte
				_, err := source.ReadAt(kind[:], handler.start+8)
				return err == nil && string(kind[:]) == "vide"
			})
		})
	})
}

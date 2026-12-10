package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path"

	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	"github.com/assurrussa/gouploads/host"
)

type resizeArtifactFiles interface {
	GetByID(context.Context, int64) (host.File, error)
	GetByIDForUpdate(context.Context, int64) (host.File, error)
	Update(context.Context, int64, host.File) error
}

type resizeArtifacts struct {
	files        resizeArtifactFiles
	storage      *videoStorage
	transaction  host.TransactionRunner
	client       *clientresizer.Service
	maximumBytes int64
}

func (a *resizeArtifacts) save(ctx context.Context, ticket resizeTicket, artifact clientresizer.JobArtifact) error {
	var contentType string
	switch ticket.OutputFormat {
	case "png":
		contentType = "image/png"
	case "mp4":
		contentType = "video/mp4"
	}
	if ticket.IdempotencyKey == "" || ticket.Profile != artifact.Preset || a.maximumBytes <= 0 ||
		a.maximumBytes == math.MaxInt64 || contentType == "" {
		return errors.New("invalid media artifact configuration")
	}
	hash := sha256.Sum256([]byte(ticket.IdempotencyKey))
	name := fmt.Sprintf("flint-resized-%x", hash[:16])
	preset := host.PresetName(name)
	file, err := a.files.GetByID(ctx, ticket.FileID)
	if err != nil {
		return err
	}
	if _, key, ok := a.storage.originalForResize(file); !ok || key != ticket.SourceKey {
		return nil // Deleted or replaced: never attach a stale result.
	}
	if readyResizeArtifact(file.GetData().Presets[preset]) {
		return nil // A retry can succeed after the remote download expires.
	}
	input, err := a.client.DownloadFile(ctx, clientresizer.RequestDownload{
		TypeMedia: ticket.MediaType, Preset: ticket.Profile, URL: artifact.URL,
	})
	if err != nil {
		return err
	}
	defer func() { _ = input.Body.Close() }()
	if input.ContentLength > a.maximumBytes || artifact.Size > a.maximumBytes {
		return errors.New("media artifact exceeds the configured size")
	}
	// Read and verify outside the file transaction. The database row is
	// locked only when committing this bounded spool to Laravel Storage.
	temp, err := os.CreateTemp("", "flint-derivative-*")
	if err != nil {
		return err
	}
	defer func() { _ = temp.Close(); _ = os.Remove(temp.Name()) }()
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(temp, digest), io.LimitReader(input.Body, a.maximumBytes+1))
	if err != nil {
		return err
	}
	if size <= 0 || size > a.maximumBytes || (input.ContentLength > 0 && size != input.ContentLength) ||
		(artifact.Size > 0 && size != artifact.Size) {
		return errors.New("invalid media artifact length")
	}
	var header [512]byte
	n, err := temp.ReadAt(header[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if http.DetectContentType(header[:n]) != contentType {
		return errors.New("invalid media artifact type")
	}
	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	output := path.Join(path.Dir(ticket.SourceKey), name+"."+ticket.OutputFormat)
	// Reserve the key before touching the disk. If the disk write succeeds
	// but the last SQL commit does not, the native deletion plan will still
	// find this object. A reservation is never exposed as a ready derivative.
	needsWrite := false
	if err := a.transaction.RunInTx(ctx, func(ctx context.Context) error {
		file, err := a.files.GetByIDForUpdate(ctx, ticket.FileID)
		if err != nil {
			return err
		}
		if _, key, ok := a.storage.originalForResize(file); !ok || key != ticket.SourceKey {
			return nil
		}
		data := file.GetData()
		if existing, reserved := data.Presets[preset]; reserved {
			if existing.RelativePath != output {
				return errors.New("media artifact reservation mismatch")
			}
			needsWrite = !readyResizeArtifact(existing)
			return nil
		}
		data.Presets[preset] = host.FilePreset{PresetName: name, RelativePath: output, MediaType: ticket.MediaType}
		file.SetData(data)
		needsWrite = true
		return a.files.Update(ctx, file.ID, file)
	}); err != nil || !needsWrite {
		return err
	}
	return a.transaction.RunInTx(ctx, func(ctx context.Context) error {
		file, err := a.files.GetByIDForUpdate(ctx, ticket.FileID)
		if err != nil {
			return err
		}
		disk, key, ok := a.storage.originalForResize(file)
		if !ok || key != ticket.SourceKey {
			return nil
		}
		data := file.GetData()
		reservation := data.Presets[preset]
		if reservation.RelativePath != output {
			return errors.New("media artifact reservation mismatch")
		}
		if readyResizeArtifact(reservation) {
			return nil
		}
		// Hold the row lock across the bounded write so native deletion
		// cannot finish removing this key before the object is written.
		if err := disk.WriteStream(ctx, output, temp); err != nil {
			return err
		}
		data.Presets[preset] = host.FilePreset{
			PresetName: name, RelativePath: output, Size: size, MimeType: contentType, MediaType: ticket.MediaType,
			ChecksumSHA256: fmt.Sprintf("%x", digest.Sum(nil)),
		}
		file.SetData(data)
		return a.files.Update(ctx, file.ID, file)
	})
}

func readyResizeArtifact(preset host.FilePreset) bool {
	return preset.RelativePath != "" && preset.Size > 0 && preset.ChecksumSHA256 != ""
}

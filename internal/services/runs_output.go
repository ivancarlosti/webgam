package services

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// OutputStream is the artifact of a run a client can download.
type OutputStream string

const (
	OutputStreamStdout OutputStream = "stdout"
	OutputStreamStderr OutputStream = "stderr"
)

// ParseOutputStream validates the :stream path segment against a small
// allow-list: the value never reaches the filesystem.
func ParseOutputStream(raw string) (OutputStream, error) {
	switch OutputStream(strings.ToLower(strings.TrimSpace(raw))) {
	case OutputStreamStdout:
		return OutputStreamStdout, nil
	case OutputStreamStderr:
		return OutputStreamStderr, nil
	default:
		return "", BadRequest(CodeInvalidRequest, "unknown output stream %q, use stdout or stderr", raw)
	}
}

// Output is one downloadable artifact. The reader is seekable so the HTTP layer
// can hand it to http.ServeContent and get Range, HEAD and caching for free.
type Output struct {
	Reader io.ReadSeeker
	Closer io.Closer
	// Stream and Name describe the file for Content-Disposition.
	Stream OutputStream
	Name   string
	Size   int64
	// ModTime feeds the Last-Modified header.
	ModTime time.Time
	// FromArtifact is false when the bytes come from the in-memory transcript,
	// which happens for a run that predates the artifacts or one that spooled
	// nothing because the budget was zero.
	FromArtifact bool
	// Complete reports whether the artifact holds everything GAM wrote.
	Complete bool
}

// Close releases the file handle, if any.
func (o *Output) Close() error {
	if o == nil || o.Closer == nil {
		return nil
	}
	return o.Closer.Close()
}

// Output opens the artifact of one run. A run whose artifact is missing is
// served from the transcript stored in the database, so the endpoint keeps
// working for the whole retention window and not only for new runs.
func (s *Runs) Output(ctx context.Context, id uint, stream OutputStream) (*Output, error) {
	view, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return openOutput(s.paths, &view, stream)
}

// openOutput is Output without the database: it decides between the artifact
// and the transcript and opens whichever exists.
func openOutput(paths *gam.Paths, view *RunView, stream OutputStream) (*Output, error) {
	path := paths.RunStdoutPath(view.ID)
	if stream == OutputStreamStderr {
		path = paths.RunStderrPath(view.ID)
	}
	name := fmt.Sprintf("run-%d-%s.log", view.ID, stream)
	file, openErr := os.Open(path)
	switch {
	case openErr == nil:
		info, statErr := file.Stat()
		if statErr != nil {
			_ = file.Close()
			return nil, Unavailable(CodeUnavailable, "cannot read the artifact of run %d: %v", view.ID, statErr)
		}
		modTime := info.ModTime()
		if view.FinishedAt != nil {
			// A finished artifact is immutable; a live one grows on every chunk.
			modTime = *view.FinishedAt
		}
		return &Output{
			Reader: file, Closer: file, Stream: stream, Name: name,
			Size: info.Size(), ModTime: modTime, FromArtifact: true,
			Complete: view.OutputComplete,
		}, nil
	case !os.IsNotExist(openErr):
		return nil, Unavailable(CodeUnavailable, "cannot open the artifact of run %d: %v", view.ID, openErr)
	}

	text := view.Stdout
	if stream == OutputStreamStderr {
		text = view.Stderr
	}
	modTime := view.CreatedAt
	if view.FinishedAt != nil {
		modTime = *view.FinishedAt
	}
	data := []byte(text)
	return &Output{
		Reader: bytes.NewReader(data), Stream: stream, Name: name,
		Size: int64(len(data)), ModTime: modTime, Complete: false,
	}, nil
}

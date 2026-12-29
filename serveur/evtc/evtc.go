// Package evtc checks that a file is a complete arcdps log. It does not depend
// on the server, and keeps the same rules as gw2_arcdps_loader/src/archive.rs.
package evtc

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrInvalid comes with every refusal due to the content of the file.
var ErrInvalid = errors.New("invalid log")

func refusal(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Check returns the extension of the log (".zevtc" or ".evtc"), deduced from its
// content. An archive is really decompressed, keeping nothing, and stops at
// maxSize: the size announced by an archive may lie.
func Check(path string, maxSize int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	start := make([]byte, 4)
	if _, err := io.ReadFull(f, start); err != nil {
		return "", refusal("empty or too short file")
	}
	if bytes.Equal(start, []byte("EVTC")) {
		if info.Size() > maxSize {
			return "", refusal("content too large")
		}
		return ".evtc", nil
	}
	if !bytes.Equal(start, []byte("PK\x03\x04")) {
		return "", refusal("neither .zevtc nor .evtc")
	}
	archive, err := zip.NewReader(f, info.Size())
	if err != nil {
		return "", refusal("unreadable or incomplete archive")
	}
	if len(archive.File) != 1 {
		return "", refusal("the archive must contain a single file")
	}
	content, err := archive.File[0].Open()
	if err != nil {
		return "", refusal("unreadable archive")
	}
	defer content.Close()
	if _, err := io.ReadFull(content, start); err != nil || !bytes.Equal(start, []byte("EVTC")) {
		return "", refusal("the archive contains no arcdps log")
	}
	read, err := io.Copy(io.Discard, io.LimitReader(content, maxSize-4+1))
	if err != nil {
		return "", refusal("damaged archive")
	}
	if read+4 > maxSize {
		return "", refusal("decompressed content too large")
	}
	return ".zevtc", nil
}

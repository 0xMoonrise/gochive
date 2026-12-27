package utils

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// TempSuffix marks files that are still being written.
const TempSuffix = ".tmp"

// WriteFileAtomic writes to a temporary file and renames it when it is
// complete, so an interrupted copy never leaves a truncated file at dst.
func WriteFileAtomic(dst string, src io.Reader) (err error) {
	tmp := dst + TempSuffix
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()

	if _, err = io.Copy(f, src); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func IsMarkdown(filename string) bool {
	return strings.EqualFold(filepath.Ext(filename), ".md")
}

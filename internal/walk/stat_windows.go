package walk

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func statArg(path string) (os.FileInfo, error) {
	// Colons outside the volume name are reserved for line suffixes, including when an NTFS stream exists.
	if strings.Contains(path[len(filepath.VolumeName(path)):], ":") {
		return nil, &fs.PathError{Op: "stat", Path: path, Err: syscall.ERROR_FILE_NOT_FOUND}
	}
	return os.Stat(path)
}

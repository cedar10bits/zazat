//go:build !windows

package walk

import "os"

func statArg(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

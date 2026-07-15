//go:build !windows

package gitworktree

import "os"

func atomicReplaceFile(src, dst string) error {
	return os.Rename(src, dst)
}

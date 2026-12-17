//go:build !windows

package transfer

import "golang.org/x/sys/unix"

// freeSpace is what the user running lazyftp may still write under dir.
func freeSpace(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

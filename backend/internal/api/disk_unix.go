//go:build !windows

package api

import "syscall"

// statfsDisk reads the filesystem holding path. Inside a container the root
// overlay reports the host disk that also holds Docker volumes.
type statfsDisk struct{ path string }

func (d statfsDisk) Usage() (used, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(d.path, &st); err != nil {
		return 0, 0, err
	}
	total = st.Blocks * uint64(st.Bsize)
	return total - st.Bavail*uint64(st.Bsize), total, nil
}

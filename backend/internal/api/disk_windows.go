package api

import "errors"

// statfsDisk is not supported on Windows (local development only).
type statfsDisk struct{ path string }

func (statfsDisk) Usage() (uint64, uint64, error) {
	return 0, 0, errors.New("disk usage: unsupported on windows")
}

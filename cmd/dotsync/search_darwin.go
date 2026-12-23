package main

import "golang.org/x/sys/unix"

// Opening a parent for traversal does not require listing its contents.
const searchOnly = unix.O_SEARCH

// _PC_CASE_SENSITIVE from Darwin's sys/unistd.h.
func detectFold(fd int) bool {
	const pcCaseSensitive = 11
	sensitive, err := unix.Fpathconf(fd, pcCaseSensitive)
	return err != nil || sensitive <= 0 // Preserve the macOS default if unavailable.
}

// An exchange requires both names to exist, even if the source was
// removed between verification and publication.
func exchangeFiles(fd int, a, b string) error {
	return unix.RenameatxNp(fd, a, fd, b, unix.RENAME_SWAP)
}

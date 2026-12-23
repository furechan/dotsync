package main

import "golang.org/x/sys/unix"

// Opening a parent for traversal does not require listing its contents.
const searchOnly = unix.O_PATH

// FS_CASEFOLD_FL from linux/fs.h. Filesystems without this ioctl
// default to byte-sensitive comparisons.
func detectFold(fd int) bool {
	const fsCasefold = 0x40000000
	flags, err := unix.IoctlGetInt(fd, unix.FS_IOC_GETFLAGS)
	return err == nil && flags&fsCasefold != 0
}

func exchangeFiles(fd int, a, b string) error {
	return unix.Renameat2(fd, a, fd, b, unix.RENAME_EXCHANGE)
}

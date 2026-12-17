package recording

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Linux O_TMPFILE creates a fresh inode with no directory entry. O_EXCL
// would permanently disable linking it. Never fall back to a named file.
func anonymous(dir *os.Root) (*os.File, error) {
	const tmpfile = 0x400000 | syscall.O_DIRECTORY
	return dir.OpenFile(".", tmpfile|os.O_WRONLY, 0600)
}

// Keep the inode alive across the writer's checked Close without exposing
// a temporary pathname or leaking the descriptor into an exec.
func pin(f *os.File) (*os.File, error) {
	fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_DUPFD_CLOEXEC, 0)
	runtime.KeepAlive(f)
	if errno != 0 {
		return nil, os.NewSyscallError("fcntl", errno)
	}
	return os.NewFile(fd, "anonymous WAV"), nil
}

// linkat(AT_EMPTY_PATH) binds the pinned inode to a new single-component
// name in the pinned directory. There is no source path to substitute.
// The standard syscall package does not export a Linkat wrapper.
func linkFile(src, dir *os.File, name string) error {
	const atEmptyPath = 0x1000
	var empty byte
	dst, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, src.Fd(), uintptr(unsafe.Pointer(&empty)), dir.Fd(), uintptr(unsafe.Pointer(dst)), atEmptyPath, 0)
	runtime.KeepAlive(src)
	runtime.KeepAlive(dir)
	if errno != 0 {
		return os.NewSyscallError("linkat", errno)
	}
	return nil
}

package recording

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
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

const (
	atEmptyPath     = 0x1000
	atSymlinkFollow = 0x400
)

type linkSource struct {
	fd    *os.File
	name  string
	flags uintptr
}

type linkFunc func(linkSource, *os.File, string, func() error) error

// Probe only the source lookup, against "." which can never be created.
// EEXIST is not a guarantee that the filesystem will accept the final link.
func selectSource(inode *os.File, root *os.Root, link linkFunc) (linkSource, error) {
	dir, err := root.Open(".")
	if err != nil {
		return linkSource{}, err
	}
	defer dir.Close()
	direct := linkSource{inode, "", atEmptyPath}
	err = link(direct, dir, ".", nil)
	if errors.Is(err, syscall.EEXIST) {
		return direct, nil
	}
	// Older kernels return ENOENT for an unprivileged AT_EMPTY_PATH.
	// Never retry a real destination or a policy/permission failure.
	if !errors.Is(err, syscall.ENOENT) {
		return linkSource{}, fmt.Errorf("AT_EMPTY_PATH: %w", err)
	}
	proc, e := os.Open("/proc/self/fd")
	if e != nil {
		return linkSource{}, e
	}
	var fs syscall.Statfs_t
	const procSuperMagic = 0x9fa0
	if e = syscall.Fstatfs(int(proc.Fd()), &fs); e != nil || fs.Type != procSuperMagic {
		proc.Close()
		return linkSource{}, errors.New("Cannot verify procfs")
	}
	// Keep both descriptors open through linkat. Only the kernel-generated
	// decimal descriptor entry is followed, never the destination.
	viaProc := linkSource{proc, strconv.FormatUint(uint64(inode.Fd()), 10), atSymlinkFollow}
	if e = link(viaProc, dir, ".", nil); !errors.Is(e, syscall.EEXIST) {
		proc.Close()
		return linkSource{}, fmt.Errorf("/proc/self/fd: %w", e)
	}
	return viaProc, nil
}

// The standard syscall package does not export a Linkat wrapper.
func linkFile(src linkSource, dir *os.File, name string, check func() error) error {
	old, err := syscall.BytePtrFromString(src.name)
	if err != nil {
		return err
	}
	dst, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	srcFD, dirFD := src.fd.Fd(), dir.Fd()
	// No filesystem work between this last deadline check and linkat.
	if check != nil {
		if err = check(); err != nil {
			return err
		}
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, srcFD, uintptr(unsafe.Pointer(old)), dirFD, uintptr(unsafe.Pointer(dst)), src.flags, 0)
	runtime.KeepAlive(src.fd)
	runtime.KeepAlive(dir)
	if errno != 0 {
		return os.NewSyscallError("linkat", errno)
	}
	return nil
}

package update

import (
	"syscall"
	"unsafe"
)

func terminal(fd uintptr) bool {
	var state syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGETA, uintptr(unsafe.Pointer(&state)))
	return errno == 0
}

func terminalSize(fd uintptr) (int, bool) {
	var size struct{ rows, cols, xpixel, ypixel uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGETA, uintptr(unsafe.Pointer(&size)))
	if errno != 0 || size.cols == 0 {
		return 0, false
	}
	return int(size.cols), true
}

package store

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var currentFamily = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFamilyName")

// family is the family name of the package the app runs from, empty when it
// runs from none.
func family() string {
	if currentFamily.Find() != nil {
		return ""
	}
	buf := make([]uint16, 256) // the name has 64 characters at most
	n := uint32(len(buf))
	if r, _, _ := currentFamily.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

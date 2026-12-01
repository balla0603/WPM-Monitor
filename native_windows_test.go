//go:build windows

package main

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeWindowsABIAndDPIAPIs(t *testing.T) {
	if unsafe.Sizeof(Msg{}) != 48 || unsafe.Sizeof(RawDevice{}) != 16 || unsafe.Sizeof(WClass{}) != 80 || unsafe.Sizeof(Paint{}) != 72 {
		t.Fatal("Unexpected x64 Win32 ABI layout")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, name := range []string{"RegisterRawInputDevices", "GetRawInputData", "GetMessageTime", "GetDpiForWindow", "SetProcessDpiAwarenessContext"} {
		if err := u.NewProc(name).Find(); err != nil {
			t.Fatal(name, err)
		}
	}
	if call(k, "GetTickCount64") == 0 {
		t.Fatal("Native clock unavailable")
	}
	r := Rect{1, 2, 3, 4}
	copy := nativeValue[Rect](ptr(&r))
	if copy != r {
		t.Fatal("native payload copy")
	}
}

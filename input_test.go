package main

import (
	"encoding/binary"
	"testing"
)

func TestRawKeyboardX64LayoutAndValidation(t *testing.T) {
	b := make([]byte, 40)
	binary.LittleEndian.PutUint32(b, 1)
	binary.LittleEndian.PutUint32(b[4:], 40)
	binary.LittleEndian.PutUint64(b[8:], 0x123456789)
	binary.LittleEndian.PutUint16(b[24:], 14)
	binary.LittleEndian.PutUint16(b[26:], 1)
	binary.LittleEndian.PutUint16(b[30:], 8)
	device, scan, v, flags, ok := decodeRawKeyboard(b)
	if !ok || device != 0x123456789 || scan != 14 || v != 8 || flags != 1 {
		t.Fatal(device, scan, v, flags, ok)
	}
	for _, bad := range [][]byte{nil, b[:39], make([]byte, 40)} {
		if _, _, _, _, ok := decodeRawKeyboard(bad); ok {
			t.Fatal("invalid raw packet")
		}
	}
	binary.LittleEndian.PutUint32(b[4:], 100)
	if _, _, _, _, ok := decodeRawKeyboard(b); ok {
		t.Fatal("oversize packet")
	}
}
func TestInputClassificationAndPhysicalRepeat(t *testing.T) {
	var s InputState
	check := func(scan, v, flags uint16, want int) {
		t.Helper()
		if got := s.input(1, scan, v, flags); got != want {
			t.Fatalf("scan=%d v=%d flags=%d got=%d want=%d", scan, v, flags, got, want)
		}
	}
	check(30, 65, 0, 0)
	check(30, 65, 0, 6)
	check(30, 65, 1, -1)
	check(30, 65, 0, 0)
	check(14, 8, 0, 1)
	check(14, 8, 0, 5)
	check(14, 8, 1, -1)
	check(28, 13, 0, 0)
	check(28, 13, 1, -1)
	check(15, 9, 0, -1)
	check(75, 37, 2, -1)
	check(29, 17, 0, -1)
	check(14, 8, 0, 3)
	check(14, 8, 1, -1)
	check(44, 90, 0, 4)
	check(44, 90, 1, -1)
	check(30, 65, 0, -1)
	check(29, 17, 1, -1)
	check(83, 46, 2, 2)
}
func TestMultiKeyboardDisconnectAndExtendedKeys(t *testing.T) {
	var s InputState
	if s.input(1, 30, 65, 0) != 0 || s.input(2, 30, 65, 0) != 0 {
		t.Fatal("devices conflated")
	}
	s.remove(1)
	if s.input(2, 30, 65, 0) != 6 || s.input(1, 30, 65, 0) != 0 {
		t.Fatal("disconnect")
	}
	s.clear()
	if s.input(1, 28, 13, 0) != 0 || s.input(1, 28, 13, 2) != 0 {
		t.Fatal("numpad Enter conflated")
	}
	s.clear()
	if len(s.held) != 0 {
		t.Fatal("held state")
	}
}
func TestShortcutsAndAltGr(t *testing.T) {
	var s InputState
	s.input(1, 56, 18, 0)
	if s.input(1, 30, 65, 0) != -1 {
		t.Fatal("Alt shortcut counted")
	}
	s.clear()
	s.input(1, 29, 17, 0)
	s.input(1, 56, 18, 2)
	if s.input(1, 18, 69, 0) != 0 {
		t.Fatal("AltGr text missed")
	}
	s.clear()
	s.input(1, 91, 91, 2)
	if s.input(1, 30, 65, 0) != -1 {
		t.Fatal("Windows shortcut counted")
	}
	s.clear()
	if s.input(1, 255, 65, 0) != -1 || s.input(1, 30, 255, 0) != -1 {
		t.Fatal("overrun accepted")
	}
}

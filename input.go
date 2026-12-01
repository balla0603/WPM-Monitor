package main

import "encoding/binary"

func decodeRawKeyboard(b []byte) (device uintptr, scan, v, flags uint16, ok bool) {
	if len(b) < 40 || binary.LittleEndian.Uint32(b[:4]) != 1 {
		return
	}
	size := binary.LittleEndian.Uint32(b[4:8])
	if size < 40 || uint64(size) > uint64(len(b)) {
		return
	}
	device = uintptr(binary.LittleEndian.Uint64(b[8:16]))
	scan = binary.LittleEndian.Uint16(b[24:26])
	flags = binary.LittleEndian.Uint16(b[26:28])
	v = binary.LittleEndian.Uint16(b[30:32])
	ok = true
	return
}

// The held-key set is transient state for repeat/modifier detection, not a log.
// It is never serialized. Device IDs prevent one keyboard masking another.
type physicalKey struct {
	Device                uintptr
	Scan, Flags, Fallback uint16
}
type InputState struct{ held map[physicalKey]uint16 }

func (s *InputState) clear() { s.held = nil }
func (s *InputState) remove(device uintptr) {
	for key := range s.held {
		if key.Device == device {
			delete(s.held, key)
		}
	}
}
func textKey(v uint16) bool {
	return v == 13 || v == 32 || v >= 48 && v <= 57 || v >= 65 && v <= 90 || v >= 96 && v <= 111 || v >= 186 && v <= 192 || v >= 219 && v <= 226
}
func (s *InputState) input(device uintptr, scan, v, flags uint16) int {
	if v >= 255 || scan == 255 {
		return -1
	}
	id := physicalKey{Device: device, Scan: scan, Flags: flags & 6}
	if scan == 0 {
		id.Fallback = v
	}
	if flags&1 != 0 {
		delete(s.held, id)
		return -1
	}
	if s.held == nil {
		s.held = map[physicalKey]uint16{}
	}
	_, repeat := s.held[id]
	s.held[id] = v
	ctrl, alt, win, rightAlt := false, false, false, false
	for key, vk := range s.held {
		ctrl = ctrl || vk == 17 || vk == 162 || vk == 163
		alt = alt || vk == 18 || vk == 164 || vk == 165
		rightAlt = rightAlt || vk == 165 || (vk == 18 && key.Flags&2 != 0)
		win = win || vk == 91 || vk == 92
	}
	if win {
		return -1
	}
	// AltGr is an input modifier on many layouts; ordinary Alt shortcuts are not text.
	altgr := rightAlt && ctrl
	if alt && !altgr {
		return -1
	}
	switch {
	case v == 8 && ctrl && !altgr:
		return 3
	case v == 8 && !ctrl:
		if repeat {
			return 5
		}
		return 1
	case v == 46 && !ctrl:
		return 2
	case v == 90 && ctrl && !altgr:
		if !repeat {
			return 4
		}
		return -1
	case (!ctrl || altgr) && textKey(v):
		if repeat {
			return 6
		}
		return 0
	}
	return -1
}

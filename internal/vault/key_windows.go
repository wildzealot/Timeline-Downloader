package vault

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// DPAPI binds the file key to the current Windows user. Never fall back
// to a machine-wide key or a plaintext case when protection fails.
func protect(in []byte, unwrap bool) ([]byte, error) {
	src := windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}
	var dst windows.DataBlob
	var err error
	if unwrap {
		err = windows.CryptUnprotectData(&src, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &dst)
	} else {
		err = windows.CryptProtectData(&src, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &dst)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(dst.Data)))
	b := unsafe.Slice(dst.Data, dst.Size)
	defer clear(b)
	return append([]byte(nil), b...), nil
}

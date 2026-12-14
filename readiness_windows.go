package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"syscall"
	"unsafe"
)

func downloadsFolder() string {
	path, _ := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DONT_VERIFY)
	return path
}

// Ask Windows about this running package. An unpackaged executable and a
// development package must never appear as Microsoft Store installations.
func windowsStoreOrigin() bool {
	fullName := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")
	origin := windows.NewLazySystemDLL("kernelbase.dll").NewProc("GetStagedPackageOrigin")
	if fullName.Find() != nil || origin.Find() != nil {
		return false
	}
	var name [256]uint16
	size := uint32(len(name))
	if rc, _, _ := fullName.Call(uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&name[0]))); rc != 0 {
		return false
	}
	const packageOriginStore = 3 // PackageOrigin_Store in appmodel.h
	var source uint32
	rc, _, _ := origin.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&source)))
	return rc == 0 && source == packageOriginStore
}

// Report only cached Windows trust. Do not initiate revocation checks or
// imply the installed application's publisher is approved by local IT.
func localSignature() string {
	path, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "unknown"
	}
	file := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: name}
	data := windows.WinTrustData{
		Size:     uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice: windows.WTD_UI_NONE, RevocationChecks: windows.WTD_REVOKE_NONE,
		UnionChoice: windows.WTD_CHOICE_FILE, StateAction: windows.WTD_STATEACTION_VERIFY,
		ProvFlags:                       windows.WTD_CACHE_ONLY_URL_RETRIEVAL | windows.WTD_REVOCATION_CHECK_NONE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&file),
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	if err == nil {
		return "verified"
	}
	if errors.Is(err, syscall.Errno(windows.TRUST_E_NOSIGNATURE)) {
		return "unsigned"
	}
	return "unknown"
}

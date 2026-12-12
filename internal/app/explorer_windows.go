//go:build windows

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

const (
	coinitApartmentThreaded = 0x2
	clsctxAll               = 0x17
	dispatchPropertyGet     = 0x2
	vtI4                    = 3
	vtBSTR                  = 8
	vtDispatch              = 9
	vtUI4                   = 19
	vtI8                    = 20
	vtUI8                   = 21
	swShow                  = 5
	swRestore               = 9
	rpcEChangedMode         = 0x80010106
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type comVariant struct {
	vt         uint16
	wReserved1 uint16
	wReserved2 uint16
	wReserved3 uint16
	val        [2]uintptr
}

type comDispParams struct {
	rgvarg            uintptr
	rgdispidNamedArgs uintptr
	cArgs             uint32
	cNamedArgs        uint32
}

var (
	clsidShellWindows = comGUID{0x9BA05972, 0xF6A8, 0x11CF, [8]byte{0xA4, 0x42, 0x00, 0xA0, 0xC9, 0x0A, 0x8F, 0x39}}
	iidIShellWindows  = comGUID{0x85CB6900, 0x4D95, 0x11CF, [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}
	iidIEnumVARIANT   = comGUID{0x00020404, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidNull           = comGUID{}

	expOle32    = syscall.NewLazyDLL("ole32.dll")
	expOleAut32 = syscall.NewLazyDLL("oleaut32.dll")
	expShell32  = syscall.NewLazyDLL("shell32.dll")
	expUser32   = syscall.NewLazyDLL("user32.dll")

	procCoInitializeEx        = expOle32.NewProc("CoInitializeEx")
	procCoUninitialize        = expOle32.NewProc("CoUninitialize")
	procCoCreateInstance      = expOle32.NewProc("CoCreateInstance")
	procVariantInit           = expOleAut32.NewProc("VariantInit")
	procVariantClear          = expOleAut32.NewProc("VariantClear")
	procILCreateFromPathW     = expShell32.NewProc("ILCreateFromPathW")
	procILFindLastID          = expShell32.NewProc("ILFindLastID")
	procILFree                = expShell32.NewProc("ILFree")
	procSHOpenFolderAndSelect = expShell32.NewProc("SHOpenFolderAndSelectItems")
	procIsIconic              = expUser32.NewProc("IsIconic")
	procShowWindow            = expUser32.NewProc("ShowWindow")
	procBringWindowToTop      = expUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow   = expUser32.NewProc("SetForegroundWindow")
)

// openPathInExplorer opens path in Windows Explorer, focusing an existing Explorer window
// already displaying that directory (or selecting the file in an existing folder window)
// instead of spawning duplicate windows.
func openPathInExplorer(path string) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	info, statErr := os.Stat(absPath)
	if statErr == nil && !info.IsDir() {
		if selectFileInExplorer(absPath) {
			return
		}
		mygo.Shell.ShowItemInFolder(absPath)
		return
	}

	_ = os.MkdirAll(absPath, 0o755)
	if focusExistingExplorerWindow(absPath) {
		return
	}
	_ = mygo.Shell.OpenPath(absPath)
}

func selectFileInExplorer(filePath string) bool {
	folderPath := filepath.Dir(filePath)
	folderPtr, err := syscall.UTF16PtrFromString(folderPath)
	if err != nil {
		return false
	}
	filePtr, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return false
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(uint32(hrInit)) >= 0 {
		defer func() { _, _, _ = procCoUninitialize.Call() }()
	} else if uint32(hrInit) != rpcEChangedMode {
		return false
	}

	pidlFolder, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(folderPtr)))
	if pidlFolder == 0 {
		return false
	}
	defer func() { _, _, _ = procILFree.Call(pidlFolder) }()

	pidlFile, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(filePtr)))
	if pidlFile == 0 {
		return false
	}
	defer func() { _, _, _ = procILFree.Call(pidlFile) }()

	childPIDL, _, _ := procILFindLastID.Call(pidlFile)
	if childPIDL == 0 {
		return false
	}

	hr, _, _ := procSHOpenFolderAndSelect.Call(pidlFolder, 1, uintptr(unsafe.Pointer(&childPIDL)), 0)
	return int32(uint32(hr)) >= 0
}

func focusExistingExplorerWindow(folderPath string) bool {
	targetNorm := normalizeWinPath(folderPath)
	if targetNorm == "" {
		return false
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(uint32(hrInit)) >= 0 {
		defer func() { _, _, _ = procCoUninitialize.Call() }()
	} else if uint32(hrInit) != rpcEChangedMode {
		return false
	}

	var sw uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellWindows)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIShellWindows)),
		uintptr(unsafe.Pointer(&sw)),
	)
	if comFailed(hr) || sw == 0 {
		return false
	}
	defer comRelease(sw)

	// IShellWindows::_NewEnum is vtable slot 9 (IUnknown 0..2, IDispatch 3..6, Count 7, Item 8, _NewEnum 9).
	var unkEnum uintptr
	if comFailed(comCall(sw, 9, uintptr(unsafe.Pointer(&unkEnum)))) || unkEnum == 0 {
		return false
	}
	defer comRelease(unkEnum)

	// IUnknown::QueryInterface is slot 0.
	var enumVar uintptr
	if comFailed(comCall(unkEnum, 0, uintptr(unsafe.Pointer(&iidIEnumVARIANT)), uintptr(unsafe.Pointer(&enumVar)))) || enumVar == 0 {
		return false
	}
	defer comRelease(enumVar)

	for {
		var item comVariant
		var fetched uint32
		_, _, _ = procVariantInit.Call(uintptr(unsafe.Pointer(&item)))
		// IEnumVARIANT::Next is slot 3.
		hrNext := comCall(enumVar, 3, 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&fetched)))
		if comFailed(hrNext) || fetched == 0 {
			_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&item)))
			break
		}
		if item.vt != vtDispatch || item.val[0] == 0 {
			_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&item)))
			continue
		}

		disp := item.val[0]
		if locURL, ok := dispatchGetLocationURL(disp); ok {
			if winPath, valid := fileURLToWindowsPath(locURL); valid && normalizeWinPath(winPath) == targetNorm {
				if hwnd, okHWND := dispatchGetHWND(disp); okHWND && hwnd != 0 {
					_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&item)))
					activateWindowHWND(hwnd)
					return true
				}
			}
		}
		_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&item)))
	}
	return false
}

func activateWindowHWND(hwnd uintptr) {
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
}

func dispatchGetLocationURL(disp uintptr) (string, bool) {
	res, ok := dispatchGetProperty(disp, "LocationURL")
	if !ok {
		return "", false
	}
	defer func() { _, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&res))) }()
	if res.vt != vtBSTR || res.val[0] == 0 {
		return "", false
	}
	return readUTF16Ptr(res.val[0]), true
}

func dispatchGetHWND(disp uintptr) (uintptr, bool) {
	res, ok := dispatchGetProperty(disp, "HWND")
	if !ok {
		return 0, false
	}
	defer func() { _, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&res))) }()
	switch res.vt {
	case vtI4:
		return uintptr(int32(res.val[0])), true
	case vtUI4:
		return uintptr(uint32(res.val[0])), true
	case vtI8, vtUI8:
		return res.val[0], true
	default:
		return 0, false
	}
}

func dispatchGetProperty(disp uintptr, propName string) (comVariant, bool) {
	var res comVariant
	_, _, _ = procVariantInit.Call(uintptr(unsafe.Pointer(&res)))

	namePtr, err := syscall.UTF16PtrFromString(propName)
	if err != nil {
		return res, false
	}
	var dispID int32
	// IDispatch::GetIDsOfNames is slot 5.
	hrID := comCall(
		disp,
		5,
		uintptr(unsafe.Pointer(&iidNull)),
		uintptr(unsafe.Pointer(&namePtr)),
		1,
		0,
		uintptr(unsafe.Pointer(&dispID)),
	)
	if comFailed(hrID) {
		return res, false
	}

	var params comDispParams
	// IDispatch::Invoke is slot 6.
	hrInv := comCall(
		disp,
		6,
		uintptr(dispID),
		uintptr(unsafe.Pointer(&iidNull)),
		0,
		dispatchPropertyGet,
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(&res)),
		0,
		0,
	)
	if comFailed(hrInv) {
		_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&res)))
		return comVariant{}, false
	}
	return res, true
}

func nativeAddr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(nativeAddr(obj))
	fn := *(*uintptr)(unsafe.Add(nativeAddr(vtbl), slot*int(unsafe.Sizeof(uintptr(0)))))
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func comFailed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

func readUTF16Ptr(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(nativeAddr(p), 2*n)) != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	s := unsafe.Slice((*uint16)(nativeAddr(p)), n)
	return syscall.UTF16ToString(s)
}

//go:build windows

package Browser

import (
	"runtime"
	"syscall"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// Minimal COM from Go, for WebView2: calls through an object's vtable,
// and objects of our own (event handlers, options) that WebView2 calls.

const (
	sOK          = 0
	eNoInterface = 0x80004002
	eNotImpl     = 0x80004001
)

// comCall calls method i of the COM object obj.
func comCall(obj unsafe.Pointer, i int, args ...uintptr) uint32 {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return uint32(r)
}

func comAddRef(obj unsafe.Pointer)  { comCall(obj, 1) }
func comRelease(obj unsafe.Pointer) { comCall(obj, 2) }

// asPointer turns an address WebView2 gave us into a pointer.
func asPointer(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

// comString converts a string WebView2 allocated, and frees it.
func comString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := win.UTF16PtrToString(p)
	win.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

// comAllocString is a string for WebView2 to free.
func comAllocString(s string) uintptr {
	u, _ := win.UTF16FromString(s)
	p, _, _ := procCoTaskMemAlloc.Call(uintptr(len(u)) * 2)
	if p == 0 {
		return 0
	}
	copy(unsafe.Slice((*uint16)(asPointer(p)), len(u)), u)
	return p
}

// comObject is an object of ours: a pointer to its vtable first, as COM
// expects. They are kept alive in comObjects, as WebView2 holds onto
// them; there are few, so reference counts are ignored.
type comObject struct {
	vtbl   *uintptr
	iid    win.GUID
	invoke func(a, b uintptr) uintptr // for handlers
}

var procCoTaskMemAlloc = win.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemAlloc")

var comObjects = map[uintptr]*comObject{}

func newComObject(vtbl []uintptr, iid win.GUID, invoke func(a, b uintptr) uintptr) *comObject {
	obj := &comObject{vtbl: &vtbl[0], iid: iid, invoke: invoke}
	comObjects[uintptr(unsafe.Pointer(obj))] = obj
	return obj
}

func (obj *comObject) ptr() uintptr { return uintptr(unsafe.Pointer(obj)) }

// forget lets the object go once WebView2 is done with it.
func (obj *comObject) forget() { delete(comObjects, obj.ptr()) }

var iidIUnknown = win.GUID{Data1: 0, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

var (
	comQueryInterface = syscall.NewCallback(func(this, riid, ppv uintptr) uintptr {
		obj := comObjects[this]
		iid := *(**win.GUID)(unsafe.Pointer(&riid))
		out := *(**uintptr)(unsafe.Pointer(&ppv))
		if obj != nil && (*iid == iidIUnknown || *iid == obj.iid) {
			*out = this
			return sOK
		}
		*out = 0
		return eNoInterface
	})
	comRefCount = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	comInvoke   = syscall.NewCallback(func(this, a, b uintptr) uintptr {
		if obj := comObjects[this]; obj != nil && obj.invoke != nil {
			return obj.invoke(a, b)
		}
		return sOK
	})
	// handlerVtbl is shared by every WebView2 completion and event
	// handler: IUnknown and Invoke(this, result-or-sender, value-or-args).
	handlerVtbl = []uintptr{comQueryInterface, comRefCount, comRefCount, comInvoke}
)

func newHandler(iid win.GUID, invoke func(a, b uintptr) uintptr) *comObject {
	return newComObject(handlerVtbl, iid, invoke)
}

// rectArgs passes a RECT by value, as each ABI does: by reference on
// amd64, in two registers on arm64, on the stack on 386.
func rectArgs(r *win.Rect) []uintptr {
	switch runtime.GOARCH {
	case "arm64":
		return []uintptr{uintptr(uint64(uint32(r.Left)) | uint64(uint32(r.Top))<<32), uintptr(uint64(uint32(r.Right)) | uint64(uint32(r.Bottom))<<32)}
	case "386", "arm":
		return []uintptr{uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom)}
	}
	return []uintptr{uintptr(unsafe.Pointer(r))}
}

func mustGUID(s string) win.GUID {
	g, err := win.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

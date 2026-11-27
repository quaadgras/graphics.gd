package XMLParser

import (
	"unsafe"

	gd "graphics.gd/internal"
	"graphics.gd/variant/Error"
)

// OpenUnsafe opens size bytes of XML at buf, as [Instance.OpenBuffer] does
// but without a copy of them being made: the parser reads from buf as it
// goes, so the memory must stay valid, and where it is, for as long as the
// parser is in use.
func (self Instance) OpenUnsafe(buf unsafe.Pointer, size int) error {
	return error(gd.ToError(Error.Code(xmlParserLoad(uintptr(gd.ObjectChecked(self.AsObject())), buf, size))))
}

// These are the engine's, by way of graphics.gd, which has no reason to
// export what is about this class alone.

//go:linkname xmlParserLoad graphics%2egd.xmlParserLoad
func xmlParserLoad(parser uintptr, buf unsafe.Pointer, size int) int

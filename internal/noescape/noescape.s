// noescape.s is intentionally empty. Its presence marks the package as
// containing assembly, which lets the bodyless //go:noescape declarations in
// noescape.go be defined via //go:linkname. It is assembled with
// `go tool asm`, so the symbols end up in go.o, which the Go linker already
// tags with a non-executable .note.GNU-stack: the package has no cgo, so
// nothing here is handed to the C assembler (see discussion #310).

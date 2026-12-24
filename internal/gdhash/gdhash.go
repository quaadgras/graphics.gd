// Package gdhash hashes the contents of values, for the arrays and dictionaries that are kept in Go.
package gdhash

import (
	"encoding/binary"
	"hash/fnv"
	"io"
	"math"
	"reflect"
)

// Containers are how [Hash.Value] sees inside of the containers of other packages: each
// writes what v has in it to the hash, and reports whether v is a container of its own.
var Containers []func(h Hash, v any) bool

// maxDepth is how deep values are walked, so that one which contains itself has an end.
const maxDepth = 32

// Hash of values that equal each other is the same.
type Hash struct {
	w interface {
		io.Writer
		Sum32() uint32
	}
	depth int
}

// New returns a hash of nothing yet.
func New() Hash { return Hash{w: fnv.New32a()} }

// Sum32 returns the hash of the values so far.
func (h Hash) Sum32() uint32 { return h.w.Sum32() }

func (h Hash) uint64(v uint64) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], v)
	h.w.Write(buf[:])
}

// Value adds v, by its contents.
func (h Hash) Value(v any) {
	if h.depth > maxDepth {
		return
	}
	h.depth++
	for _, container := range Containers {
		if container(h, v) {
			return
		}
	}
	if variant, ok := v.(interface{ Interface() any }); ok {
		h.Value(variant.Interface())
		return
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Invalid:
		h.uint64(0)
	case reflect.Interface, reflect.Pointer:
		if rv.IsNil() {
			h.uint64(0)
			return
		}
		h.Value(rv.Elem().Interface())
	case reflect.Bool:
		if rv.Bool() {
			h.uint64(1)
		} else {
			h.uint64(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		h.uint64(uint64(rv.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		h.uint64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		h.uint64(math.Float64bits(rv.Float() + 0)) // -0 equals 0.
	case reflect.String:
		h.string(rv.String())
	case reflect.Slice, reflect.Array:
		h.uint64(uint64(rv.Len()))
		for i := range rv.Len() {
			h.Value(rv.Index(i).Interface())
		}
	case reflect.Struct:
		var exported bool
		for i := range rv.NumField() {
			if rv.Type().Field(i).IsExported() {
				exported = true
				h.Value(rv.Field(i).Interface())
			}
		}
		if text, ok := v.(interface{ String() string }); ok && !exported {
			h.string(text.String())
		}
	}
}

func (h Hash) string(s string) {
	h.uint64(uint64(len(s)))
	io.WriteString(h.w, s)
}

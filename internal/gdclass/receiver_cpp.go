//go:build cpp

package gdclass

import "reflect"

// ReceiverOf returns the instance pointer of a virtual-call receiver, which is
// always a pointer (the registered *T).
func ReceiverOf(class any) Receiver { return Receiver(reflect.ValueOf(class).UnsafePointer()) }

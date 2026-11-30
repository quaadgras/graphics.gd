//go:build !cpp

package gdclass

import "unsafe"

// ReceiverOf extracts the instance pointer from a virtual-call receiver
// interface without going through reflect. Virtual receivers are always
// pointer-shaped (the registered *T), so the interface data word is the
// receiver itself.
func ReceiverOf(class any) Receiver {
	return Receiver((*[2]unsafe.Pointer)(unsafe.Pointer(&class))[1])
}

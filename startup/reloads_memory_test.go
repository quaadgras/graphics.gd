//go:build reloads && !wasip1

package startup

import "testing"

func TestReloadsMemory(t *testing.T) {
	var memory reloadsMemory
	const page = 1 << 16
	for range 100 { // 200GB, if any of it stayed.
		guest := memory.Allocate(0, 2<<30)
		small := guest.Reallocate(page)
		if small[page-1] != 0 {
			t.Fatal("a guest was given what another wrote")
		}
		small[page-1] = 1
		large := guest.Reallocate(16 * page)
		if &small[0] != &large[0] {
			t.Fatal("it moved as it grew")
		}
		if large[page-1] != 1 || large[16*page-1] != 0 {
			t.Fatal("it did not grow")
		}
		if guest.Reallocate(3<<30) != nil {
			t.Fatal("it grew past its most")
		}
		guest.Free()
		if small[page-1] != 1 { // until the next is closed.
			t.Fatal("it was gone at once")
		}
	}
}

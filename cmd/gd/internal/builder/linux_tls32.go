package builder

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
)

// fixThreadLocals32 corrects each place in a 32-bit x86 shared library where
// the Go program finds its thread-local storage, as linked by zig's linker.
//
// Go leaves two relocations for the same four bytes of such an instruction:
// R_386_GOTPC (from here to the global offset table) and R_386_TLS_GOTIE
// (from that table to the variable's slot in it), for a linker to add up,
// as GNU's does. zig's (lld) applies each to what was there before either,
// so only the second is left, and the program crashes when it is loaded.
//
// zig has no way to ask its linker to keep the relocations, so the places
// are found by what Go has there: a call of one of its functions that
// return their caller's address in a register, then a load relative to that
// register, of the offset that only the second relocation leaves for a
// thread-local slot. A place that already has the sum is left as it is, and
// a library with neither is an error.
func fixThreadLocals32(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS32 || file.Machine != elf.EM_386 {
		return fmt.Errorf("%s is not a 32-bit x86 library", path)
	}
	table := file.Section(".got.plt") // where an offset into the table is from
	if table == nil {
		return fmt.Errorf("%s has no global offset table", path)
	}
	// the slots that the loader puts a thread-local variable's offset in.
	slots := make(map[uint32]bool)
	for _, section := range file.Sections {
		if section.Type != elf.SHT_REL || section.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		rels, err := section.Data()
		if err != nil {
			return err
		}
		for i := 0; i+8 <= len(rels); i += 8 {
			if elf.R_386(rels[i+4]) == elf.R_386_TLS_TPOFF {
				slots[binary.LittleEndian.Uint32(rels[i:])] = true
			}
		}
	}
	if len(slots) == 0 {
		return fmt.Errorf("%s has no thread-local slots", path)
	}
	var fixed, kept int
	for _, prog := range file.Progs {
		if prog.Type != elf.PT_LOAD || prog.Flags&elf.PF_X == 0 {
			continue
		}
		text := data[prog.Off : prog.Off+prog.Filesz]
		addr := uint32(prog.Vaddr)
		for i := 0; i+11 <= len(text); i++ {
			// call rel32; mov disp32(%base), %reg
			if text[i] != 0xE8 || text[i+5] != 0x8B || text[i+6]&0xC0 != 0x80 {
				continue
			}
			base := text[i+6] & 7
			if base == 4 { // has another byte, and is not what Go has here.
				continue
			}
			// the function called: mov (%esp), %base; ret
			target := int64(i) + 5 + int64(int32(binary.LittleEndian.Uint32(text[i+1:])))
			if target < 0 || target+4 > int64(len(text)) {
				continue
			}
			if f := text[target:]; f[0] != 0x8B || f[1] != base<<3|4 || f[2] != 0x24 || f[3] != 0xC3 {
				continue
			}
			// (the register holds the address of the load, and the offset
			// is two bytes into it, which Go adds to either relocation.)
			place := addr + uint32(i) + 7
			value := binary.LittleEndian.Uint32(text[i+7:])
			switch {
			case slots[value-2+uint32(table.Addr)]: // only the second was applied
				binary.LittleEndian.PutUint32(text[i+7:], value+uint32(table.Addr)-place)
				fixed++
			case slots[value-2+place]: // their sum
				kept++
			}
		}
	}
	if fixed+kept == 0 {
		return fmt.Errorf("%s: found nowhere that the Go program finds its thread-local storage", path)
	}
	if fixed == 0 {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, info.Mode())
}

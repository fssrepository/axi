package native

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
)

// LinuxELF writes one read/execute segment and a non-executable stack.
// AIM and the section table are outside the segment's file range.
func LinuxELF(text, aim []byte) []byte {
	const base = 0x400000
	const start = 192 // ELF64 header, two program headers, align text to 64.
	const names = "\x00.text\x00.axi.aim\x00.shstrtab\x00"
	end := uint64(start + len(text))
	stringsAt := end + uint64(len(aim))
	sectionsAt := (stringsAt + uint64(len(names)) + 7) &^ 7
	var out bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&out, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(elf.Header64{Ident: [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1}, Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: 1,
		Entry: base + start, Phoff: 64, Shoff: sectionsAt, Ehsize: 64, Phentsize: 56, Phnum: 2, Shentsize: 64, Shnum: 4, Shstrndx: 3})
	write(elf.Prog64{Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_X), Vaddr: base, Paddr: base, Filesz: end, Memsz: end, Align: 4096})
	write(elf.Prog64{Type: uint32(elf.PT_GNU_STACK), Flags: uint32(elf.PF_R | elf.PF_W), Align: 16})
	out.Write(make([]byte, start-out.Len()))
	out.Write(text)
	out.Write(aim)
	out.WriteString(names)
	out.Write(make([]byte, int(sectionsAt)-out.Len()))
	write(elf.Section64{})
	write(elf.Section64{Name: 1, Type: uint32(elf.SHT_PROGBITS), Flags: uint64(elf.SHF_ALLOC | elf.SHF_EXECINSTR), Addr: base + start, Off: start, Size: uint64(len(text)), Addralign: 64})
	write(elf.Section64{Name: 7, Type: uint32(elf.SHT_PROGBITS), Off: end, Size: uint64(len(aim)), Addralign: 1})
	write(elf.Section64{Name: 16, Type: uint32(elf.SHT_STRTAB), Off: stringsAt, Size: uint64(len(names)), Addralign: 1})
	return out.Bytes()
}

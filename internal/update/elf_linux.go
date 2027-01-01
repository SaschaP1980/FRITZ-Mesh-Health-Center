//go:build linux

package update

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"io"
)

// ValidateOpenWrtExecutable checks the actual executable header and MIPS
// ABI flags independently of signed BUILD-INFO.json. No execution is involved.
func ValidateOpenWrtExecutable(r io.ReaderAt) error {
	bad := errors.New("update_elf_abi_invalid")
	var header [52]byte
	if _, e := r.ReadAt(header[:], 0); e != nil {
		return bad
	}
	// ELF32 big endian, MIPS32 O32 ABI, non-N32, executable.
	flags := binary.BigEndian.Uint32(header[36:40])
	if flags&0xf0000000 != 0x50000000 || flags&0x0000f000 != 0x00001000 || flags&0x20 != 0 {
		return bad
	}
	f, e := elf.NewFile(r)
	if e != nil {
		return bad
	}
	defer f.Close()
	if f.Class != elf.ELFCLASS32 || f.Data != elf.ELFDATA2MSB || f.Machine != elf.EM_MIPS || f.Type != elf.ET_EXEC || f.Entry == 0 {
		return bad
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC {
			return bad
		}
	}
	section := f.Section(".MIPS.abiflags")
	if section == nil || section.Size != 24 || section.Flags&elf.SHF_COMPRESSED != 0 {
		return bad
	}
	data, e := section.Data()
	if e != nil || len(data) != 24 || binary.BigEndian.Uint16(data[:2]) != 0 || data[2] != 32 || data[3] != 1 || data[4] != 1 || data[7] != 3 {
		return bad
	}
	return nil
}

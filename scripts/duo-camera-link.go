// SPDX-License-Identifier: GPL-3.0-or-later
// Finalize the two camera adapters when using an existing ISP without Xcode.
// build-duo-camera.py builds this with a temporary Go overlay so it can use
// the toolchain's Mach-O code signer without modifying GOROOT.
package main

import (
	"bytes"
	"cmd/internal/codesign"
	"debug/macho"
	"encoding/binary"
	"os"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	if len(os.Args) != 2 {
		panic("expected a Duo camera module name")
	}
	name := os.Args[1]
	if name != "preview" && name != "camera-view" {
		panic("unknown Duo module")
	}
	obj, err := macho.Open("duo-" + name + ".o")
	check(err)
	defer obj.Close()
	if obj.Type != macho.TypeObj || obj.Cpu != macho.CpuArm64 || obj.SubCpu != 0x80000002 {
		panic("Duo module must be compiled for the arm64e ABI")
	}
	b, err := os.ReadFile("duo-" + name + ".linked")
	check(err)
	m, err := macho.NewFile(bytes.NewReader(b))
	check(err)
	if m.Type != macho.TypeDylib || m.Cpu != obj.Cpu || (m.SubCpu != 0 && m.SubCpu != obj.SubCpu) ||
		m.ByteOrder != binary.LittleEndian {
		panic("unexpected Duo link target")
	}
	// NDK 29's Darwin LLD accepts -arch arm64e but drops the subtype of
	// the input object. Preserve the compiler's ABI in our output header
	// before signing. An arm64-only library cannot load in these processes.
	m.ByteOrder.PutUint32(b[8:12], obj.SubCpu)
	t := m.Segment("__TEXT")
	sig, ok := codesign.FindCodeSigCmd(m)
	if !ok || t == nil || t.Offset != 0 || uint64(sig.Dataoff)+uint64(sig.Datasize) != uint64(len(b)) {
		panic("missing text or signing space")
	}
	id := "o3-" + name
	size := int64(sig.Dataoff)
	if codesign.Size(size, id) > int64(sig.Datasize) {
		panic("Duo signature would not fit")
	}
	out := make([]byte, sig.Datasize)
	codesign.Sign(out, bytes.NewReader(b), id, size, int64(t.Offset), int64(t.Filesz), false)
	copy(b[sig.Dataoff:], out)
	check(os.WriteFile("idroid-duo-"+name+".dylib", b, 0755))
}

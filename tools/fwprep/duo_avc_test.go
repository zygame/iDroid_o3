// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAVCProbe(t *testing.T) {
	b := make([]byte, 256)
	for _, off := range []int{16, 32, 70, 88, 200} {
		le.PutUint32(b[off:], 123456)
	}
	if !slices.Equal(avcCandidates(b, wordDigest(123456)), []int{32, 88}) || len(avcCandidates(b, wordDigest(123457))) != 0 {
		t.Fatal("unaligned or incomplete context")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "dyld_shared_cache_arm64e_x1")
	if err := os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	probeDuoAVC(dir)
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, b) || fileExists(filepath.Join(dir, "idroid-avc-1534.log")) {
		t.Fatal("unknown cache must be untouched")
	}
}

func TestDuoAVCReport(t *testing.T) {
	dir, path := prewarmFixture(t, duoCacheUUID, nil, nil)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copy(b[0x400:], "/System/Library/AppleH264SW\x00")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "idroid-avc-1533.log"), []byte("H264SW base=stale"), 0600); err != nil {
		t.Fatal(err)
	}
	probeDuoAVC(dir)
	data, err := os.ReadFile(filepath.Join(dir, "idroid-avc-1534.log"))
	if err != nil || !bytes.Contains(data, []byte("sites=0")) {
		t.Fatalf("report %s: %v", data, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, b) {
		t.Fatal("modified cache")
	}
}

func TestAVCBranchOffset(t *testing.T) {
	for _, offset := range []int32{-1048576, -4, 0, 12, 144, 1048572} {
		for _, low := range []uint32{0, 1, 8, 15, 31} {
			w := uint32(0x34000000) | (uint32(offset/4)&0x7ffff)<<5 | low
			if got := avcBranchOffset(w); got != offset {
				t.Fatalf("word %#x offset %d, want %d", w, got, offset)
			}
		}
	}
}

func TestDuoAlwaysOverlay(t *testing.T) {
	if len(duoAlwaysPatches) != 1 {
		t.Fatalf("len(duoAlwaysPatches) = %d, want 1", len(duoAlwaysPatches))
	}
	prod := duoAlwaysPatches[0]
	if prod.addr != 0x243c9e100 || !slices.Equal(prod.words, []uint32{0x34000068}) ||
		prod.wordSum != wordDigest(0x34000488) || prod.contextBack != 32 ||
		prod.contextBytes != 96 || len(prod.contextSum) != 64 || prod.addr&3 != 0 {
		t.Fatalf("unexpected production duoAlwaysPatches[0]: %+v", prod)
	}

	oldPatches := duoAlwaysPatches
	defer func() { duoAlwaysPatches = oldPatches }()

	const (
		base   = uint64(0x243c9e000)
		target = uint64(0x243c9e100)
		foff   = uint64(0x1000)
		origW  = uint32(0x34000488)
		patchW = uint32(0x34000068)
		ctxOff = foff + (target - base) - 32
	)
	sub := make([]byte, 0x2000)
	copy(sub, "dyld_v1  arm64e_x1")
	le.PutUint32(sub[0x10:], 0x40)
	le.PutUint32(sub[0x14:], 1)
	le.PutUint64(sub[0x40:], base)
	le.PutUint64(sub[0x48:], 0x1000)
	le.PutUint64(sub[0x50:], foff)
	le.PutUint32(sub[0x40+24:], 5)
	le.PutUint32(sub[0x40+28:], 5)
	for i := uint64(0); i < 96; i += 4 {
		le.PutUint32(sub[ctxOff+i:], 0xD503201F)
	}
	le.PutUint32(sub[foff+(target-base):], origW)
	ctxSum := sha256.Sum256(sub[ctxOff : ctxOff+96])
	duoAlwaysPatches = []duoAlwaysPatch{{
		addr:         target,
		wordSum:      wordDigest(origW),
		contextBack:  32,
		contextBytes: 96,
		contextSum:   hex.EncodeToString(ctxSum[:]),
		words:        []uint32{patchW},
	}}

	makeMain := func(uuid string) []byte {
		h := make([]byte, 0x200)
		copy(h, "dyld_v1  arm64e_x1")
		id, err := hex.DecodeString(uuid)
		if err != nil {
			t.Fatal(err)
		}
		copy(h[0x58:], id)
		return h
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	dir := t.TempDir()
	mainPath := filepath.Join(dir, "dyld_shared_cache_arm64e_x1")
	subPath := mainPath + ".44"
	alwaysPath := filepath.Join(dir, alwaysFile)
	mainData := makeMain(duoCacheUUID)
	write(mainPath, mainData)
	write(subPath, sub)

	// Case 1: matching executable subcache writes idroid-always idempotently without modifying caches.
	want := "uuid " + duoCacheUUID + "\n243c9e100 34000068\nend\n"
	for range 2 {
		if err := saveCPUOverlay(dir); err != nil {
			t.Fatalf("saveCPUOverlay: %v", err)
		}
		got, err := os.ReadFile(alwaysPath)
		if err != nil || string(got) != want {
			t.Fatalf("idroid-always = %q, %v; want %q", got, err, want)
		}
		if fileExists(filepath.Join(dir, cpuFile)) || fileExists(filepath.Join(dir, cpuAppsFile)) {
			t.Fatal("unexpected CPU overlay created for Duo cache")
		}
	}
	if gotMain, err := os.ReadFile(mainPath); err != nil || !bytes.Equal(gotMain, mainData) {
		t.Fatal("main cache was modified")
	}
	if gotSub, err := os.ReadFile(subPath); err != nil || !bytes.Equal(gotSub, sub) {
		t.Fatal("subcache was modified")
	}

	// Case 2: mutating context outside the target word fails and removes stale idroid-always.
	badCtx := slices.Clone(sub)
	badCtx[ctxOff] ^= 1
	write(subPath, badCtx)
	if saveCPUOverlay(dir) == nil {
		t.Fatal("accepted mutated context")
	}
	if fileExists(alwaysPath) {
		t.Fatal("stale idroid-always remained after context mismatch")
	}

	// Case 3: mutating the target word itself fails and leaves no idroid-always.
	badWord := slices.Clone(sub)
	badWord[foff+(target-base)] ^= 1
	write(subPath, badWord)
	if saveCPUOverlay(dir) == nil {
		t.Fatal("accepted mutated target word")
	}
	if fileExists(alwaysPath) {
		t.Fatal("idroid-always created after target word mismatch")
	}

	// Case 4: non-executable mapping fails even when bytes match.
	nonExec := slices.Clone(sub)
	le.PutUint32(nonExec[0x40+28:], 1)
	write(subPath, nonExec)
	if saveCPUOverlay(dir) == nil {
		t.Fatal("accepted non-executable mapping")
	}
	if fileExists(alwaysPath) {
		t.Fatal("idroid-always created for non-executable mapping")
	}

	// Case 5: unknown UUID in _x1 cache is ignored cleanly.
	write(subPath, sub)
	write(mainPath, makeMain(phoneCacheUUID))
	if err := saveCPUOverlay(dir); err != nil {
		t.Fatalf("unknown UUID _x1 saveCPUOverlay: %v", err)
	}
	if fileExists(alwaysPath) {
		t.Fatal("idroid-always created for unknown _x1 UUID")
	}

	// Case 6: plain arm64e cache carrying duoCacheUUID is ignored cleanly.
	plainDir := t.TempDir()
	plainMain := filepath.Join(plainDir, "dyld_shared_cache_arm64e")
	plainData := makeMain(duoCacheUUID)
	copy(plainData, "dyld_v1  arm64e")
	write(plainMain, plainData)
	write(plainMain+".44", sub)
	if err := saveCPUOverlay(plainDir); err != nil {
		t.Fatalf("plain arm64e duoCacheUUID saveCPUOverlay: %v", err)
	}
	if fileExists(filepath.Join(plainDir, alwaysFile)) {
		t.Fatal("idroid-always created for non-_x1 cache")
	}
}

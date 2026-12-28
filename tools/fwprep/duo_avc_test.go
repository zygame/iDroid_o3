// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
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

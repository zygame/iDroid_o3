// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A dyld export trie built from explicit nodes, as the locator reads one: each node a
// terminal size, its terminal, a child count, and label/offset pairs. Child offsets are
// written as three-byte ULEBs so a node's size does not depend on where it lands.
type trieNode struct {
	terminal []byte
	children []trieChild
}

type trieChild struct {
	label string
	node  *trieNode
}

func uleb(v uint64) []byte {
	var out []byte
	for {
		c := byte(v & 0x7F)
		v >>= 7
		if v == 0 {
			return append(out, c)
		}
		out = append(out, c|0x80)
	}
}

func buildTrie(root *trieNode) []byte {
	size := func(n *trieNode) int {
		s := len(uleb(uint64(len(n.terminal)))) + len(n.terminal) + 1
		for _, c := range n.children {
			s += len(c.label) + 1 + 3
		}
		return s
	}
	offsets := map[*trieNode]int{}
	var place func(n *trieNode, at int) int
	place = func(n *trieNode, at int) int {
		offsets[n] = at
		at += size(n)
		for _, c := range n.children {
			at = place(c.node, at)
		}
		return at
	}
	out := make([]byte, place(root, 0))
	var write func(n *trieNode)
	write = func(n *trieNode) {
		p := offsets[n]
		p += copy(out[p:], uleb(uint64(len(n.terminal))))
		p += copy(out[p:], n.terminal)
		out[p] = byte(len(n.children))
		p++
		for _, c := range n.children {
			p += copy(out[p:], c.label)
			p++ // the label's NUL
			v := uint64(offsets[c.node])
			out[p], out[p+1], out[p+2] = byte(v&0x7F)|0x80, byte(v>>7&0x7F)|0x80, byte(v>>14&0x7F)
			p += 3
			write(c.node)
		}
	}
	write(root)
	return out
}

// A defined symbol's terminal: flags, then the offset from the image's header.
func trieSymbol(value uint64) *trieNode {
	return &trieNode{terminal: append(uleb(0), uleb(value)...)}
}

func TestExportTrieLookup(t *testing.T) {
	trie := buildTrie(&trieNode{children: []trieChild{
		{"_", &trieNode{children: []trieChild{
			{"FigCapturePreloadShaders", trieSymbol(0x1300)},
			{"PrewarmThreadSafeSBPs", trieSymbol(0x1200)},
			{"Reexported", &trieNode{terminal: append(uleb(exportFlagReexport), append(uleb(3), 0)...)}},
		}}},
		{"plain", trieSymbol(0x1400)},
	}})
	for _, c := range []struct {
		name  string
		flags uint64
		value uint64
		found bool
	}{
		{"_FigCapturePreloadShaders", 0, 0x1300, true},
		{"_PrewarmThreadSafeSBPs", 0, 0x1200, true},
		{"_Reexported", exportFlagReexport, 3, true},
		{"plain", 0, 0x1400, true},
		{"PrewarmThreadSafeSBPs", 0, 0, false},   // the underscore is part of the name
		{"_PrewarmThreadSafeSBP", 0, 0, false},   // a prefix of a symbol is not one
		{"_PrewarmThreadSafeSBPsX", 0, 0, false}, // nor is a symbol a prefix of the name
		{"_Missing", 0, 0, false},
		{"", 0, 0, false},
	} {
		flags, value, found := exportTrieLookup(trie, c.name)
		if flags != c.flags || value != c.value || found != c.found {
			t.Errorf("lookup %q = flags %#x, value %#x, found %v; want %#x, %#x, %v",
				c.name, flags, value, found, c.flags, c.value, c.found)
		}
	}
	// A trie cut short, or pointing outside itself, finds nothing and does not run away.
	for _, bad := range [][]byte{
		{},
		{0},
		trie[:len(trie)/2],
		{0, 1, '_', 0, 0xFF, 0xFF, 0x7F}, // a child offset past the end
		{0xFF, 0xFF, 0xFF, 0xFF, 0x7F},   // a terminal larger than the trie
	} {
		if _, _, found := exportTrieLookup(bad, "_PrewarmThreadSafeSBPs"); found {
			t.Errorf("lookup in % x found a symbol", bad)
		}
	}
}

func TestScanBL(t *testing.T) {
	const base, target = 0x180001000, 0x180001200
	words := []uint32{
		branch(base, target) | 0x80000000,          // the call
		branch(base+4, target+4) | 0x80000000,      // a call elsewhere
		branch(base+8, target),                     // a tail branch, not a call
		insnNop,                                    // already skipped
		0x94000000,                                 // a BL to itself
		branch(base+20, target-0x400) | 0x80000000, // backwards, elsewhere
		branch(base+24, target) | 0x80000000,       // the call again
	}
	b := make([]byte, 4*len(words))
	for i, w := range words {
		le.PutUint32(b[4*i:], w)
	}
	got := scanBL(b, base, target)
	want := []uint64{base, base + 24}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("scanBL = %#x, want %#x", got, want)
	}
	if got := scanBL(b, base, target+0x1000); len(got) != 0 {
		t.Errorf("scanBL for an uncalled target = %#x", got)
	}
	// Backwards calls decode too.
	if to, ok := blTarget(base+0x400, branch(base+0x400, target)|0x80000000); !ok || to != target {
		t.Errorf("blTarget backwards = %#x, %v", to, ok)
	}
}

// A Duo cache in one file, holding a CMCapture whose text and export trie are the
// caller's to arrange: the image table names it, its header carries __TEXT (one
// instruction section), __LINKEDIT and the trie, and the words at textOff are the
// caller's. The prewarm and preload symbols sit in the text at the offsets below.
const (
	prewarmFixtureBase = 0x180000000
	prewarmFixtureText = 0x1000 // the instruction section's offset from the base
	prewarmSymbolOff   = 0x1200
	preloadSymbolOff   = 0x1300
)

func prewarmFixture(t *testing.T, uuid string, trie []byte, words []uint32) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "dyld_shared_cache_arm64e_x1")
	b := make([]byte, 0x8000)
	copy(b, "dyld_v1  arm64e_x1")
	id, err := hex.DecodeString(uuid)
	if err != nil {
		t.Fatal(err)
	}
	copy(b[0x58:], id)
	put := func(off uint64, v uint32) { le.PutUint32(b[off:], v) }
	put64 := func(off uint64, v uint64) { le.PutUint64(b[off:], v) }
	// One mapping: the image at its base, in the file at 0x4000.
	put(0x10, 0x200)
	put(0x14, 1)
	put64(0x200, prewarmFixtureBase)
	put64(0x208, 0x4000)
	put64(0x210, 0x4000)
	put(0x21C, 5) // r-x
	// The image table: CMCapture at the base.
	put(0x1C0, 0x300)
	put(0x1C4, 1)
	put64(0x300, prewarmFixtureBase)
	put(0x318, 0x400)
	copy(b[0x400:], cmCaptureImage+"\x00")

	// CMCapture's Mach-O header at the mapping's start.
	h := uint64(0x4000)
	put(h, machMagic64)
	put(h+4, cpuTypeArm64)
	const textCmd, linkeditCmd, trieCmd = 72 + 80, 72, 16
	put(h+16, 3)
	put(h+20, textCmd+linkeditCmd+trieCmd)
	lc := h + 32
	put(lc, lcSegment64)
	put(lc+4, textCmd)
	copy(b[lc+8:], "__TEXT")
	put64(lc+24, prewarmFixtureBase)
	put64(lc+32, 0x2000)
	put(lc+60, 5)
	put(lc+64, 1)
	sect := lc + 72
	copy(b[sect:], "__text")
	copy(b[sect+16:], "__TEXT")
	put64(sect+32, prewarmFixtureBase+prewarmFixtureText)
	put64(sect+40, 0x400)
	put(sect+64, sectInstrPure|sectInstrSome)
	lc += textCmd
	put(lc, lcSegment64)
	put(lc+4, linkeditCmd)
	copy(b[lc+8:], "__LINKEDIT")
	put64(lc+24, prewarmFixtureBase+0x2000)
	put64(lc+32, 0x1000)
	put64(lc+40, 0x2000) // fileoff: the trie's offset is from the image's start
	put64(lc+48, 0x1000)
	lc += linkeditCmd
	put(lc, lcDyldExportsTrie)
	put(lc+4, trieCmd)
	put(lc+8, 0x2000)
	put(lc+12, uint32(len(trie)))
	copy(b[h+0x2000:], trie)
	for i, w := range words {
		put(h+prewarmFixtureText+uint64(4*i), w)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func prewarmTrie(prewarm bool) []byte {
	children := []trieChild{{"FigCapturePreloadShaders", trieSymbol(preloadSymbolOff)}}
	if prewarm {
		children = append(children, trieChild{"PrewarmThreadSafeSBPs", trieSymbol(prewarmSymbolOff)})
	}
	return buildTrie(&trieNode{children: []trieChild{{"_", &trieNode{children: children}}}})
}

func TestSkipDuoShaderPrewarm(t *testing.T) {
	old := prewarmLogf
	defer func() { prewarmLogf = old }()
	var lines []string
	prewarmLogf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	logged := func(want string) bool {
		for _, l := range lines {
			if strings.Contains(l, want) {
				return true
			}
		}
		return false
	}
	call := branch(prewarmFixtureBase+prewarmFixtureText, prewarmFixtureBase+prewarmSymbolOff) | 0x80000000
	wordAt := func(path string, off uint64) uint32 {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return le.Uint32(b[0x4000+prewarmFixtureText+off:])
	}

	// The one call site is skipped, and a second run finds nothing to do.
	lines = nil
	dir, path := prewarmFixture(t, duoCacheUUID, prewarmTrie(true),
		[]uint32{call, branch(prewarmFixtureBase+prewarmFixtureText+4, prewarmFixtureBase+preloadSymbolOff) | 0x80000000, insnRet})
	skipDuoShaderPrewarm(dir)
	if got := wordAt(path, 0); got != insnNop {
		t.Errorf("the call site is %#08x, want a nop", got)
	}
	if got := wordAt(path, 4); got == insnNop {
		t.Error("another call was skipped too")
	}
	if !logged("is now a nop") || !logged("_FigCapturePreloadShaders") {
		t.Errorf("log %q does not say what was done", lines)
	}
	lines = nil
	replayDuoPrewarm(dir)
	if !logged("retained: the one call site") || !logged("is now a nop") {
		t.Fatalf("missing retained result: %q", lines)
	}
	lines = nil
	skipDuoShaderPrewarm(dir)
	if !logged("no direct BL") {
		t.Errorf("a second run logged %q", lines)
	}

	// Two call sites: not the one call the phone skips, so neither is touched, and
	// both are named for a hardcoded entry.
	lines = nil
	dir, path = prewarmFixture(t, duoCacheUUID, prewarmTrie(true), []uint32{call,
		branch(prewarmFixtureBase+prewarmFixtureText+4, prewarmFixtureBase+prewarmSymbolOff) | 0x80000000})
	skipDuoShaderPrewarm(dir)
	if wordAt(path, 0) != call || !logged("2 direct BLs") || !logged("word sha256") {
		t.Errorf("two call sites: word %#08x, log %q", wordAt(path, 0), lines)
	}

	// The symbol is not exported: nothing is guessed, and the log says what would
	// locate it.
	lines = nil
	dir, path = prewarmFixture(t, duoCacheUUID, prewarmTrie(false), []uint32{call})
	skipDuoShaderPrewarm(dir)
	if wordAt(path, 0) != call || !logged("not exported") || !logged("local symbols") {
		t.Errorf("unexported symbol: word %#08x, log %q", wordAt(path, 0), lines)
	}

	// Another cache (the phone's, which has the skip by address) is left alone and
	// unremarked.
	lines = nil
	dir, path = prewarmFixture(t, phoneCacheUUID, prewarmTrie(true), []uint32{call})
	skipDuoShaderPrewarm(dir)
	if wordAt(path, 0) != call || len(lines) != 0 {
		t.Errorf("the phone's cache: word %#08x, log %q", wordAt(path, 0), lines)
	}

	// No cache at all: silent, and no failure.
	lines = nil
	skipDuoShaderPrewarm(t.TempDir())
	if len(lines) != 0 {
		t.Errorf("no cache logged %q", lines)
	}
}

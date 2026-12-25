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
			{"ExactFit", &trieNode{terminal: append(uleb(0), uleb(0x42)...)}},
			{"Absolute", &trieNode{terminal: append(uleb(0x02), uleb(0x1200)...)}},
			{"StubResolver", &trieNode{terminal: append(uleb(exportFlagStubAndResolver), append(uleb(0x1200), uleb(0x1210)...)...)}},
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
		{"_ExactFit", 0, 0x42, true},
		{"_Absolute", 0x02, 0x1200, true},
		{"_StubResolver", exportFlagStubAndResolver, 0x1200, true},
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
	// Exact-fit multi-byte termSize terminal (flags + padded value filling termSize).
	multiTerm := append(uleb(0), uleb(0x1234)...)
	for len(multiTerm) < 130 {
		multiTerm = append(multiTerm, 0)
	}
	multiTrie := buildTrie(&trieNode{children: []trieChild{{"_M", &trieNode{terminal: multiTerm}}}})
	if flags, value, found := exportTrieLookup(multiTrie, "_M"); !found || flags != 0 || value != 0x1234 {
		t.Errorf("multi-byte termSize lookup = flags %#x, value %#x, found %v; want 0, 0x1234, true",
			flags, value, found)
	}
	// A trie cut short, pointing outside itself, or with a terminal whose value spills past
	// termSize finds nothing and does not run away.
	for _, bad := range [][]byte{
		{},
		{0},
		trie[:len(trie)/2],
		{0, 1, '_', 0, 0xFF, 0xFF, 0x7F}, // a child offset past the end
		{0xFF, 0xFF, 0xFF, 0xFF, 0x7F},   // a terminal larger than the trie
		{0, 1, 'a', 0, 5, 1, 0, 0x80, 1}, // value ULEB spills past termSize (node 5: termSize=1, flags=0, value=0x80,0x01)
	} {
		name := "_PrewarmThreadSafeSBPs"
		if len(bad) == 9 {
			name = "a"
		}
		if _, _, found := exportTrieLookup(bad, name); found {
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

	// Re-export (0x08), absolute (0x02), and stub+resolver (0x10) entries must not be accepted
	// as regular PrewarmThreadSafeSBPs definitions.
	for _, tc := range []struct {
		label string
		flags uint64
		value uint64
	}{
		{"reexport", exportFlagReexport, prewarmSymbolOff},
		{"absolute", 0x02, prewarmSymbolOff},
		{"stub_and_resolver", exportFlagStubAndResolver, prewarmSymbolOff},
	} {
		trie := buildTrie(&trieNode{children: []trieChild{{"_", &trieNode{children: []trieChild{
			{"FigCapturePreloadShaders", trieSymbol(preloadSymbolOff)},
			{"PrewarmThreadSafeSBPs", &trieNode{terminal: append(uleb(tc.flags), uleb(tc.value)...)}},
		}}}}})
		lines = nil
		dir, path = prewarmFixture(t, duoCacheUUID, trie, []uint32{call})
		skipDuoShaderPrewarm(dir)
		if wordAt(path, 0) != call || !logged("not exported") {
			t.Errorf("%s symbol was not rejected: word %#08x, log %q", tc.label, wordAt(path, 0), lines)
		}
	}

	// Empty retained scan file logs explicitly instead of emitting a blank "retained: " line.
	emptyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(emptyDir, prewarmReport), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	lines = nil
	replayDuoPrewarm(emptyDir)
	if !logged("empty") || logged("retained: ") {
		t.Errorf("empty replay logged %q", lines)
	}
}

func TestDuoPrewarmPatchKeepNotRestored(t *testing.T) {
	const site = uint64(0x1B074E658)
	var found *codePatch
	for i := range duoCodePatches {
		if duoCodePatches[i].addr == site {
			found = &duoCodePatches[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("duoCodePatches missing %#x", site)
	}
	if !found.keep {
		t.Fatalf("duoCodePatches[%#x].keep = false, want true", site)
	}
	if len(found.words) != 1 || found.words[0] != insnNop {
		t.Fatalf("duoCodePatches[%#x].words = %#x, want [%#x]", site, found.words, insnNop)
	}
	if found.sum != "0c5825e6a2d28ff5a0950f788d54e955d6352bf5541c68fdc7a337a6100639c0" {
		t.Fatalf("duoCodePatches[%#x].sum = %q", site, found.sum)
	}

	// Build a minimal cache mapping covering site with the matching BL word (from 24B91034),
	// apply activePatches, and verify idroid-restore does not record site.
	orig := branch(site, 0x1B074E9B8) | 0x80000000
	if got := wordDigest(orig); got != found.sum {
		t.Fatalf("constructed BL digest = %s, want %s", got, found.sum)
	}
	buf := make([]byte, 0x8000)
	le.PutUint32(buf[0x10:], 0x4000) // mappingOffset
	le.PutUint32(buf[0x14:], 1)      // mappingCount
	le.PutUint64(buf[0x4000:], site&^0xFFF)
	le.PutUint64(buf[0x4008:], 0x4000)
	le.PutUint64(buf[0x4010:], 0x4000)
	le.PutUint32(buf[0x401C:], 5)
	off := uint64(0x4000) + (site & 0xFFF)
	le.PutUint32(buf[off:], orig)

	oldActive := activePatches
	activePatches = []codePatch{*found}
	replaced.Lock()
	oldUUID, oldWords := replaced.uuid, replaced.words
	replaced.uuid, replaced.words = duoCacheUUID, map[uint64]uint32{}
	replaced.Unlock()
	t.Cleanup(func() {
		activePatches = oldActive
		replaced.Lock()
		replaced.uuid, replaced.words = oldUUID, oldWords
		replaced.Unlock()
	})

	n, err := applyCodePatches(buf)
	if err != nil || n != 1 {
		t.Fatalf("applyCodePatches = (%d, %v), want (1, nil)", n, err)
	}
	if got := le.Uint32(buf[off:]); got != insnNop {
		t.Fatalf("patched word = %#x, want %#x", got, insnNop)
	}
	replaced.Lock()
	_, saved := replaced.words[site]
	replaced.Unlock()
	if saved {
		t.Fatalf("keep:true patch %#x was recorded in replaced.words", site)
	}
	dir := t.TempDir()
	if err := saveReplaced(dir); err != nil {
		t.Fatalf("saveReplaced: %v", err)
	}
	if err := saveAppsRestore(dir); err != nil {
		t.Fatalf("saveAppsRestore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, restoreFile)); !os.IsNotExist(err) {
		t.Fatalf("unexpected %s created for keep:true patch only", restoreFile)
	}
	if _, err := os.Stat(filepath.Join(dir, appsRestoreFile)); !os.IsNotExist(err) {
		t.Fatalf("unexpected %s created for keep:true patch only", appsRestoreFile)
	}
}


// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The cameracaptured ISP shader prewarm, skipped on the iPhone Duo's cache as it is on the
// phone's. On the phone that is one entry of codePatches (cache.go, phone-9): the call of
// PrewarmThreadSafeSBPs inside FigCapturePreloadShaders' background block, at a hardcoded
// address in the phone cache (24B156), known by the digest of the word it replaces. The
// Duo's cache (24B91034, arm64e_x1) is its own build, so the same call is at another
// address, and duoCodePatches has no entry for it: cameracaptured there dlopens the
// Apple-ISP VideoProcessor bundles and compiles their pipelines through gpu-host at
// startup, some of which the translator refuses, before Camera is even opened.
//
// No Duo cache is to hand where this is written, so the address is not guessed. Instead
// the call is located in the cache on the device, by name: CMCapture's export trie names
// PrewarmThreadSafeSBPs where it is exported, and its instruction sections are scanned
// for a direct BL to it. The call is skipped (a nop, as on the phone, keeping the rest of
// the block so its semaphore and completion flag still finish) only where exactly one
// such call site exists. Every other outcome — the symbol not exported, no direct call,
// several calls, a cache that cannot be read as expected — leaves the cache as it was,
// says so in the log with what was found (addresses, and the digest of each candidate
// word, which is what a hardcoded entry would need), and never fails the boot: a prewarm
// that runs is the state the Duo has today, not a reason to stop. The word replaced is
// not kept for ikernel to restore where a GPU runs (codePatch.keep): the skip is wanted
// with and without one, as on the phone.

const duoCacheUUID = "fc6d6d5139133c879f9daff2afe3e936"

// The image whose export trie and text are looked at, by its path in the cache's image
// table.
const cmCaptureImage = "/System/Library/PrivateFrameworks/CMCapture.framework/CMCapture"

// The names tried in the trie, with and without the C symbol's underscore. The first is
// the call to skip; the second is what cameracaptured calls, logged so that a cache
// where the first is not exported still says where the prewarm starts.
var (
	prewarmSymbols = []string{"_PrewarmThreadSafeSBPs", "PrewarmThreadSafeSBPs"}
	preloadSymbols = []string{"_FigCapturePreloadShaders", "FigCapturePreloadShaders"}
)

// prewarmLogf is one line of the fwprep log of the run that patches the cache
// (fwprep-job.log before a boot, fwprep.log at install; both are collected). A variable
// so tests can read the lines.
var prewarmLogf = func(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "fwprep: camera prewarm (Duo): "+format+"\n", args...)
}

type addrRange struct{ addr, size uint64 }

func (r addrRange) contains(addr uint64) bool {
	return addr >= r.addr && addr-r.addr < r.size
}

// A cache file and its mappings, for translating an unslid address to the file that
// holds it.
type cacheFileMaps struct {
	path string
	maps []mapping
}

// locate finds the file and offset holding [addr, addr+size), where one mapping of one
// file holds it whole.
func locate(files []cacheFileMaps, addr, size uint64) (string, uint64, bool) {
	for _, f := range files {
		for _, m := range f.maps {
			if addr >= m.addr && size <= m.size && addr-m.addr <= m.size-size {
				return f.path, m.foff + addr - m.addr, true
			}
		}
	}
	return "", 0, false
}

// readCacheAt copies size bytes at addr out of the cache.
func readCacheAt(files []cacheFileMaps, addr, size uint64) ([]byte, bool) {
	path, off, ok := locate(files, addr, size)
	if !ok {
		return nil, false
	}
	var out []byte
	err := mapFile(path, func(b []byte) error {
		if off > uint64(len(b)) || size > uint64(len(b))-off {
			return fmt.Errorf("out of range")
		}
		out = append([]byte(nil), b[off:off+size]...)
		return nil
	})
	return out, err == nil
}

const (
	lcDyldInfo        = 0x22
	lcDyldInfoOnly    = 0x80000022
	lcDyldExportsTrie = 0x80000033

	exportFlagKindMask        = 0x03
	exportFlagKindRegular     = 0x00
	exportFlagReexport        = 0x08
	exportFlagStubAndResolver = 0x10
)

// What the locator needs of CMCapture's Mach-O header.
type cmCaptureHeader struct {
	sections []addrRange // instruction sections
	// The export trie's place as the load commands name it: a file offset and size,
	// and the __LINKEDIT segment that maps file offsets to addresses in a plain
	// Mach-O. In a shared cache the offset may instead be from the image's base or
	// from __LINKEDIT's start, so all three readings are tried and only one whose
	// trie names a symbol in the text is believed (trieCandidates).
	trieOff, trieSize    uint64
	linkeditAddr         uint64
	linkeditFileOff      uint64
	hasLinkedit, hasTrie bool
	textAddr             uint64
}

// parseCMCaptureHeader reads the Mach-O header at the start of b (the mapping that holds
// it, from the header on), for the image at imageAddr.
func parseCMCaptureHeader(b []byte, imageAddr uint64) (*cmCaptureHeader, error) {
	if len(b) < 32 || le.Uint32(b) != machMagic64 || le.Uint32(b[4:]) != cpuTypeArm64 {
		return nil, fmt.Errorf("not an arm64 Mach-O header")
	}
	ncmds, cmdsSize := le.Uint32(b[16:]), uint64(le.Uint32(b[20:]))
	if ncmds > 512 || cmdsSize > uint64(len(b))-32 {
		return nil, fmt.Errorf("%d load commands of %d bytes do not fit", ncmds, cmdsSize)
	}
	h := &cmCaptureHeader{}
	for i, lc := uint32(0), uint64(32); i < ncmds; i++ {
		if lc+8 > 32+cmdsSize {
			return nil, fmt.Errorf("load command %d is truncated", i)
		}
		cmd, size := le.Uint32(b[lc:]), uint64(le.Uint32(b[lc+4:]))
		if size < 8 || lc+size > 32+cmdsSize {
			return nil, fmt.Errorf("load command %d of %d bytes does not fit", i, size)
		}
		c := b[lc : lc+size]
		switch cmd {
		case lcSegment64:
			if size < 72 {
				return nil, fmt.Errorf("a segment command of %d bytes", size)
			}
			name := strings.TrimRight(string(c[8:24]), "\x00")
			vmaddr, fileoff := le.Uint64(c[24:]), le.Uint64(c[40:])
			nsects := uint64(le.Uint32(c[64:]))
			if 72+nsects*80 > size {
				return nil, fmt.Errorf("segment %s claims %d sections in %d bytes", name, nsects, size)
			}
			switch name {
			case "__TEXT":
				h.textAddr = vmaddr
			case "__LINKEDIT":
				h.linkeditAddr, h.linkeditFileOff, h.hasLinkedit = vmaddr, fileoff, true
			}
			for s := uint64(0); s < nsects; s++ {
				sect := c[72+s*80:]
				addr, ssize := le.Uint64(sect[32:]), le.Uint64(sect[40:])
				flags := le.Uint32(sect[64:])
				if flags&(sectInstrPure|sectInstrSome) != 0 && ssize > 0 && addr != 0 {
					h.sections = append(h.sections, addrRange{addr, ssize})
				}
			}
		case lcDyldExportsTrie:
			if size >= 16 {
				h.trieOff, h.trieSize, h.hasTrie = uint64(le.Uint32(c[8:])), uint64(le.Uint32(c[12:])), true
			}
		case lcDyldInfo, lcDyldInfoOnly:
			if size >= 48 && !h.hasTrie {
				h.trieOff, h.trieSize = uint64(le.Uint32(c[40:])), uint64(le.Uint32(c[44:]))
				h.hasTrie = h.trieSize > 0
			}
		}
		lc += size
	}
	if len(h.sections) == 0 {
		return nil, fmt.Errorf("no instruction sections")
	}
	return h, nil
}

// trieCandidates is where the export trie may be, by the readings of its file offset
// above, most standard first, without repeats.
func (h *cmCaptureHeader) trieCandidates(imageAddr uint64) []uint64 {
	var out []uint64
	add := func(addr uint64) {
		for _, a := range out {
			if a == addr {
				return
			}
		}
		out = append(out, addr)
	}
	if h.hasLinkedit && h.trieOff >= h.linkeditFileOff {
		add(h.linkeditAddr + h.trieOff - h.linkeditFileOff)
	}
	add(imageAddr + h.trieOff)
	if h.hasLinkedit {
		add(h.linkeditAddr + h.trieOff)
	}
	return out
}

func (h *cmCaptureHeader) inText(addr uint64) bool {
	for _, s := range h.sections {
		if s.contains(addr) {
			return true
		}
	}
	return false
}

// readULEB reads a ULEB128 at off, bounded by the trie and by 64 bits.
func readULEB(b []byte, off uint64) (uint64, uint64, bool) {
	var v uint64
	for i := uint64(0); ; i++ {
		if off+i >= uint64(len(b)) || i > 9 {
			return 0, 0, false
		}
		c := b[off+i]
		if i == 9 && c > 1 {
			return 0, 0, false
		}
		v |= uint64(c&0x7F) << (7 * i)
		if c&0x80 == 0 {
			return v, off + i + 1, true
		}
	}
}

// exportTrieLookup finds name in a dyld export trie: its flags and its value (for a
// defined symbol, the offset from the image's Mach-O header). A re-export's value is the
// library ordinal instead; the caller tells them apart by the flags.
func exportTrieLookup(trie []byte, name string) (flags, value uint64, found bool) {
	node, rest := uint64(0), name
	for depth := 0; depth < 128; depth++ {
		termSize, p, ok := readULEB(trie, node)
		if !ok || termSize > uint64(len(trie)) || p+termSize > uint64(len(trie)) {
			return 0, 0, false
		}
		termEnd := p + termSize
		if rest == "" {
			if termSize == 0 {
				return 0, 0, false
			}
			flags, p, ok = readULEB(trie, p)
			if !ok || p > termEnd {
				return 0, 0, false
			}
			value, after, ok := readULEB(trie, p)
			if !ok || after > termEnd {
				return 0, 0, false
			}
			return flags, value, true
		}
		p += termSize
		if p >= uint64(len(trie)) {
			return 0, 0, false
		}
		children := int(trie[p])
		p++
		next := uint64(0)
		for i := 0; i < children; i++ {
			end := p
			for end < uint64(len(trie)) && trie[end] != 0 {
				end++
			}
			if end >= uint64(len(trie)) {
				return 0, 0, false
			}
			label := string(trie[p:end])
			child, after, ok := readULEB(trie, end+1)
			if !ok || child >= uint64(len(trie)) {
				return 0, 0, false
			}
			p = after
			if label != "" && strings.HasPrefix(rest, label) {
				rest, next = rest[len(label):], child
				break
			}
		}
		if next == 0 {
			return 0, 0, false
		}
		node = next
	}
	return 0, 0, false
}

// blTarget is where the BL at pc goes, where w is one.
func blTarget(pc uint64, w uint32) (uint64, bool) {
	if w&0xFC000000 != 0x94000000 {
		return 0, false
	}
	imm := int64(int32(w<<6) >> 6) // imm26, sign-extended
	return uint64(int64(pc) + imm*4), true
}

// scanBL is the addresses in b (the words at baseAddr on) of the BLs to target.
func scanBL(b []byte, baseAddr, target uint64) []uint64 {
	var out []uint64
	for off := 0; off+4 <= len(b); off += 4 {
		pc := baseAddr + uint64(off)
		if to, ok := blTarget(pc, le.Uint32(b[off:])); ok && to == target {
			out = append(out, pc)
		}
	}
	return out
}

func wordDigest(w uint32) string {
	var b [4]byte
	le.PutUint32(b[:], w)
	sum := sha256.Sum256(b[:])
	return hex.EncodeToString(sum[:])
}

// skipDuoShaderPrewarm makes the skip above in the cache in dir, where it is the Duo's.
// It reports only through prewarmLogf and never fails its caller.
func skipDuoShaderPrewarm(dir string) {
	main := mainCacheFile(dir)
	var report strings.Builder
	record := func(format string, args ...any) {
		prewarmLogf(format, args...)
		fmt.Fprintf(&report, format+"\n", args...)
	}
	defer func() {
		if r := recover(); r != nil {
			record("scan stopped (%v)", r)
		}
		if report.Len() > 0 && strings.HasSuffix(main, "_x1") {
			if err := writeFileAtomic(filepath.Join(dir, prewarmReport), []byte(report.String())); err != nil {
				prewarmLogf("cannot retain scan result: %v", err)
			}
		}
	}()
	f, err := os.Open(main)
	if err != nil {
		return // no cache here: patchCache and prepareCache have their own say
	}
	uuid := make([]byte, 16)
	_, err = f.ReadAt(uuid, 0x58)
	f.Close()
	if err != nil || fmt.Sprintf("%x", uuid) != duoCacheUUID {
		if strings.HasSuffix(main, "_x1") && fmt.Sprintf("%x", uuid) != phoneCacheUUID {
			record("unrecognized Duo cache UUID or short header, skipped")
		}
		return
	}
	skipDuoShaderPrewarmIn(dir, main, record)
}

// fwprep-job.log is truncated on every boot. Retain the one-time scan next to
// its cache, and replay it on stamp hits without rescanning the cache.
const prewarmReport = "idroid-prewarm-1506.log"

func replayDuoPrewarm(dir string) {
	f, err := os.Open(filepath.Join(dir, prewarmReport))
	if err != nil {
		prewarmLogf("no retained scan result")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16*1024))
	if err != nil {
		prewarmLogf("cannot read retained scan result: %v", err)
		return
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		prewarmLogf("retained scan result was empty")
		return
	}
	for _, line := range strings.Split(text, "\n") {
		prewarmLogf("retained: %s", line)
	}
}

func probeISPCallSite(files []cacheFileMaps, header *cmCaptureHeader, retPC uint64, logf func(string, ...any)) {
	callPC := uint64(0)
	if retPC >= 4 {
		callPC = retPC - 4
		if header.inText(callPC) {
			if b, ok := readCacheAt(files, callPC, 4); ok {
				w := le.Uint32(b)
				if dst, isBL := blTarget(callPC, w); isBL {
					logf("ISP %#x (ret %#x) BL %#x local=%t sha256=%s", callPC, retPC, dst, header.inText(dst), wordDigest(w))
					return
				}
			}
		}
	}
	if header.inText(retPC) {
		if b, ok := readCacheAt(files, retPC, 4); ok {
			w := le.Uint32(b)
			if dst, isBL := blTarget(retPC, w); isBL {
				logf("ISP %#x (at addr) BL %#x local=%t sha256=%s", retPC, dst, header.inText(dst), wordDigest(w))
				return
			}
		}
	}
	logf("ISP %#x/%#x no direct BL", callPC, retPC)
}

func skipDuoShaderPrewarmIn(dir, main string, prewarmLogf func(string, ...any)) {
	images, err := imageAddresses(main, []string{cmCaptureImage})
	if err != nil || len(images) != 1 {
		prewarmLogf("CMCapture is in the image table %d times (%v); the prewarm is left as it is", len(images), err)
		return
	}
	imageAddr := images[0]

	all, err := filepath.Glob(filepath.Join(dir, "dyld_shared_cache_arm64e*"))
	if err != nil {
		prewarmLogf("cannot list the cache files (%v); the prewarm is left as it is", err)
		return
	}
	sort.Strings(all)
	var files []cacheFileMaps
	for _, p := range all {
		if !cacheFileName.MatchString(filepath.Base(p)) {
			continue
		}
		_ = mapFile(p, func(b []byte) error {
			if len(b) < 7 || !strings.HasPrefix(string(b[:7]), "dyld_v1") {
				return nil
			}
			if maps, err := plainMappings(b); err == nil {
				files = append(files, cacheFileMaps{p, maps})
			}
			return nil
		})
	}
	if len(files) == 0 {
		prewarmLogf("no readable cache file in %s; the prewarm is left as it is", dir)
		return
	}

	// CMCapture's header, in whichever file holds it: the mapping's bytes from the
	// header to the mapping's end, which the load commands must fit in.
	path, off, ok := locate(files, imageAddr, 32)
	if !ok {
		prewarmLogf("CMCapture at %#x is in no cache mapping; the prewarm is left as it is", imageAddr)
		return
	}
	var header *cmCaptureHeader
	_ = mapFile(path, func(b []byte) error {
		end := uint64(len(b))
		for _, fm := range files {
			if fm.path != path {
				continue
			}
			for _, m := range fm.maps {
				if imageAddr >= m.addr && imageAddr-m.addr < m.size {
					end = m.foff + m.size
				}
			}
		}
		if off > end || end > uint64(len(b)) {
			return fmt.Errorf("out of range")
		}
		var err error
		header, err = parseCMCaptureHeader(b[off:end], imageAddr)
		return err
	})
	if header == nil {
		prewarmLogf("CMCapture at %#x has no header this can read; the prewarm is left as it is", imageAddr)
		return
	}
	if !header.hasTrie || header.trieSize == 0 || header.trieSize > 256<<20 {
		prewarmLogf("CMCapture at %#x (%d instruction sections) names no usable export trie "+
			"(offset %#x, %d bytes); the prewarm is left as it is",
			imageAddr, len(header.sections), header.trieOff, header.trieSize)
		return
	}

	// The symbols, from whichever reading of the trie's offset yields a trie that
	// names one of them in CMCapture's text.
	var prewarm, preload uint64
	var prewarmName, preloadName string
	for _, at := range header.trieCandidates(imageAddr) {
		trie, ok := readCacheAt(files, at, header.trieSize)
		if !ok {
			continue
		}
		lookup := func(names []string) (uint64, string) {
			for _, name := range names {
				flags, value, found := exportTrieLookup(trie, name)
				if found && flags&exportFlagReexport == 0 &&
					flags&exportFlagStubAndResolver == 0 &&
					flags&exportFlagKindMask == exportFlagKindRegular &&
					header.inText(imageAddr+value) {
					return imageAddr + value, name
				}
			}
			return 0, ""
		}
		if a, n := lookup(prewarmSymbols); a != 0 {
			prewarm, prewarmName = a, n
		}
		if a, n := lookup(preloadSymbols); a != 0 {
			preload, preloadName = a, n
		}
		if prewarm != 0 && preload != 0 {
			break
		}
	}
	if preload != 0 {
		prewarmLogf("CMCapture at %#x exports %s at %#x", imageAddr, preloadName, preload)
	} else {
		prewarmLogf("CMCapture at %#x does not export FigCapturePreloadShaders where this can read it", imageAddr)
	}
	if prewarm == 0 {
		// Return PCs from the 1507 ISP bundle load. Read only, never patch by proximity.
		if imageAddr == 0x1b0404000 && preload == 0x1b074d93c {
			for _, retPC := range []uint64{0x1b074e658, 0x1b0750284, 0x1b0490740} {
				probeISPCallSite(files, header, retPC, prewarmLogf)
			}
		}
		prewarmLogf("PrewarmThreadSafeSBPs is not exported by CMCapture, so its call site cannot be " +
			"located by name and no address is guessed; the prewarm is left as it is. " +
			"Locating it needs the Duo cache's local symbols (the .symbols file the install discards) " +
			"or a hardcoded address from them, as the phone's entry in codePatches has")
		return
	}
	prewarmLogf("CMCapture exports %s at %#x; scanning %d instruction sections for its call",
		prewarmName, prewarm, len(header.sections))

	// Every direct BL to it in CMCapture's instruction sections.
	var sites []uint64
	for _, sect := range header.sections {
		if sect.addr%4 != 0 {
			prewarmLogf("instruction section at %#x is not word-aligned; not scanned", sect.addr)
			continue
		}
		for _, fm := range files {
			for _, m := range fm.maps {
				if m.initp&4 == 0 {
					continue
				}
				lo := max(sect.addr, m.addr)
				hi := min(sect.addr+sect.size, m.addr+m.size)
				if lo >= hi {
					continue
				}
				_ = mapFile(fm.path, func(b []byte) error {
					from, to := m.foff+lo-m.addr, m.foff+hi-m.addr
					if to > uint64(len(b)) {
						return fmt.Errorf("out of range")
					}
					sites = append(sites, scanBL(b[from:to], lo, prewarm)...)
					return nil
				})
			}
		}
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i] < sites[j] })
	describe := func(addr uint64) string {
		word, ok := readCacheAt(files, addr, 4)
		if !ok {
			return fmt.Sprintf("%#x (unreadable)", addr)
		}
		return fmt.Sprintf("%#x (word sha256 %s)", addr, wordDigest(le.Uint32(word)))
	}
	switch len(sites) {
	case 1:
		site := sites[0]
		desc := describe(site) // of the word as found, before it becomes a nop
		path, off, ok := locate(files, site, 4)
		if !ok {
			prewarmLogf("the one call site %s is in no cache mapping; the prewarm is left as it is", desc)
			return
		}
		done := false
		_ = mapFile(path, func(b []byte) error {
			if off+4 > uint64(len(b)) {
				return fmt.Errorf("out of range")
			}
			if to, isBL := blTarget(site, le.Uint32(b[off:])); !isBL || to != prewarm {
				return fmt.Errorf("changed underfoot")
			}
			le.PutUint32(b[off:], insnNop)
			done = true
			return nil
		})
		if done {
			prewarmLogf("the one call site %s is now a nop: cameracaptured skips the ISP shader "+
				"prewarm, as on the phone; shaders Camera uses still compile when it opens", desc)
		} else {
			prewarmLogf("the one call site %s could not be rewritten; the prewarm is left as it is", desc)
		}
	case 0:
		prewarmLogf("no direct BL to PrewarmThreadSafeSBPs in CMCapture's text: already skipped, " +
			"called through a stub, or not called directly; the prewarm is left as it is")
	default:
		var list []string
		for _, site := range sites {
			list = append(list, describe(site))
		}
		prewarmLogf("%d direct BLs to PrewarmThreadSafeSBPs (%s): not the one call the phone "+
			"skips, so none is touched; the prewarm is left as it is",
			len(sites), strings.Join(list, ", "))
	}
}

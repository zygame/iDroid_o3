// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A single instruction matching #2892 is not evidence that the surrounding
// frame-number checks are identical. Never install a patch from this scan.
func probeDuoAVC(dir string) {
	main := mainCacheFile(dir)
	if !strings.HasSuffix(main, "_x1") {
		return
	}
	f, err := os.Open(main)
	if err != nil {
		return
	}
	defer f.Close()
	var id [16]byte
	if _, err = f.ReadAt(id[:], 0x58); err != nil || fmt.Sprintf("%x", id) != duoCacheUUID {
		return
	}
	report := filepath.Join(dir, "idroid-avc-1534.log")
	if b, err := os.ReadFile(report); err == nil && strings.HasPrefix(string(b), "H264SW base=") && len(b) < 16384 {
		fmt.Fprintf(os.Stderr, "fwprep: Duo AVC probe %s\n", b)
		return
	}
	result := duoAVCReport(dir, main)
	fmt.Fprintf(os.Stderr, "fwprep: Duo AVC probe %s\n", result)
	if strings.Contains(result, "sites=") {
		_ = writeFileAtomic(report, []byte(result))
	}
}

func duoAVCReport(dir, main string) string {
	images, err := matchingImages(main, func(name string) bool { return strings.Contains(strings.ToLower(filepath.Base(name)), "h264sw") })
	if err != nil || len(images) != 1 {
		return fmt.Sprintf("H264SW images=%d error=%v", len(images), err)
	}
	base := images[0]
	files := cacheMappings(dir)
	head, ok := readCacheAt(files, base, 32)
	if !ok || len(head) != 32 || le.Uint32(head[20:]) > 1<<20 {
		return "header unavailable"
	}
	raw, ok := readCacheAt(files, base, 32+uint64(le.Uint32(head[20:])))
	if !ok {
		return "load commands unavailable"
	}
	h, err := parseCMCaptureHeader(raw, base)
	if err != nil {
		return "invalid image"
	}
	var detail strings.Builder
	sites := 0
	for _, section := range h.sections {
		if section.size > 16<<20 {
			return "oversized text"
		}
		code, ok := readCacheAt(files, section.addr, section.size)
		if !ok {
			return "unmapped text"
		}
		for _, i := range avcCandidates(code, "9b8402508b5fcaa482a2300aacc7bbe77762bd698de8c86b7de0ea0d67b7511c") {
			sites++
			if sites <= 32 {
				// #2892 redirects a frame to a nearby equality check. Report
				// the local branch shape as well as a fingerprint, never raw image bytes.
				fmt.Fprintf(&detail, " pc=%#x context_sha256=%x", section.addr+uint64(i), sha256.Sum256(code[i-32:i+64]))
				for j := i; j < i+64; j += 4 {
					w := le.Uint32(code[j:])
					delta := avcBranchOffset(w)
					switch {
					case w&0x7e000000 == 0x34000000:
						fmt.Fprintf(&detail, " cb%d@%d>%d", (w>>24)&1, j-i, j-i+int(delta))
					case w&0xff000010 == 0x54000000:
						fmt.Fprintf(&detail, " cond%d@%d>%d", w&15, j-i, j-i+int(delta))
					case w&0x7fe0fc1f == 0x6b00001f: // CMP (register, unshifted)
						fmt.Fprintf(&detail, " cmp@%d(r%d,r%d)", j-i, (w>>5)&31, (w>>16)&31)
					case w&0x7fe00c10 == 0x7a400000: // CCMP (register)
						fmt.Fprintf(&detail, " ccmp%d@%d", (w>>12)&15, j-i)
					case w&0xfc000000 == 0x14000000:
						fmt.Fprintf(&detail, " b@%d>%d", j-i, j-i+int(int32(w<<6)>>4))
					}
				}
			}
		}
	}
	return fmt.Sprintf("H264SW base=%#x sites=%d%s", base, sites, detail.String())
}

func avcCandidates(code []byte, digest string) []int {
	want, err := hex.DecodeString(digest)
	if err != nil || len(want) != 32 {
		return nil
	}
	var sites []int
	for i := 32; i+64 <= len(code); i += 4 {
		if sha256.Sum256(code[i:i+4]) == [32]byte(want) {
			sites = append(sites, i)
		}
	}
	return sites
}

// CBZ/CBNZ and B.cond encode a signed 19-bit word offset at bits 23:5.
// Exclude all five low register/condition bits before scaling to bytes.
func avcBranchOffset(w uint32) int32 {
	return (int32(w<<8) >> 13) * 4
}

type duoAlwaysPatch struct {
	addr         uint64
	wordSum      string // SHA-256 (hex) of the original len(words)*4 bytes at addr
	contextBack  uint64 // bytes before addr included in contextSum
	contextBytes uint64 // total bytes starting at addr-contextBack for contextSum
	contextSum   string // optional SHA-256 (hex) of [addr-contextBack, addr-contextBack+contextBytes)
	words        []uint32
}

// H264SW (iPhone Duo 24B91034, arm64e_x1): same frame_num repeat bug as 24B156 (#2892).
// With gaps enabled, a non-reference B picture repeating the preceding reference's
// frame_num takes the frame path (cbz w8, +144 at 0x243c9e100), skipping the field
// path's equality check at 0x243c9e10c (+12) and displacing real references so decoded
// frames turn green. Branch frames to +12 (cbz w8, 0x243c9e10c = 0x34000068) before the
// common modular successor check (+152).
var duoAlwaysPatches = []duoAlwaysPatch{
	{
		addr:         0x243c9e100,
		wordSum:      "9b8402508b5fcaa482a2300aacc7bbe77762bd698de8c86b7de0ea0d67b7511c",
		contextBack:  32,
		contextBytes: 96,
		contextSum:   "5de02064d06689da5b962625ff2749b2de877205bbba33e4c423b12f2db3dfb2",
		words:        []uint32{0x34000068},
	},
}

func cacheMappingsFor(dir, mainBase string) []cacheFileMaps {
	all, err := filepath.Glob(filepath.Join(dir, mainBase+"*"))
	if err != nil {
		return nil
	}
	sort.Strings(all)
	var files []cacheFileMaps
	for _, p := range all {
		base := filepath.Base(p)
		if !cacheFileName.MatchString(base) || (base != mainBase && !strings.HasPrefix(base, mainBase+".")) {
			continue
		}
		_ = readCacheFile(p, func(b []byte) error {
			if len(b) < 7 || !strings.HasPrefix(string(b[:7]), "dyld_v1") {
				return nil
			}
			if maps, err := plainMappings(b); err == nil {
				files = append(files, cacheFileMaps{p, maps})
			}
			return nil
		})
	}
	return files
}

func readExecCacheAt(files []cacheFileMaps, addr, size uint64) ([]byte, bool) {
	for _, f := range files {
		for _, m := range f.maps {
			if m.initp&4 == 0 || addr < m.addr || size > m.size || addr-m.addr > m.size-size {
				continue
			}
			off := m.foff + (addr - m.addr)
			var out []byte
			err := readCacheFile(f.path, func(b []byte) error {
				if off > uint64(len(b)) || size > uint64(len(b))-off {
					return fmt.Errorf("out of range")
				}
				out = append([]byte(nil), b[off:off+size]...)
				return nil
			})
			if err == nil {
				return out, true
			}
		}
	}
	return nil, false
}

func checkDuoAlwaysPatch(files []cacheFileMaps, p duoAlwaysPatch) error {
	if len(p.words) == 0 || p.addr&3 != 0 {
		return fmt.Errorf("invalid Duo always patch target %#x", p.addr)
	}
	wordSize := uint64(len(p.words) * 4)
	if p.contextSum != "" {
		if p.contextBack > p.addr || p.contextBytes < p.contextBack+wordSize {
			return fmt.Errorf("invalid Duo always patch context window at %#x", p.addr)
		}
		ctx, ok := readExecCacheAt(files, p.addr-p.contextBack, p.contextBytes)
		if !ok {
			return fmt.Errorf("missing executable context at %#x", p.addr)
		}
		ctxHash := sha256.Sum256(ctx)
		if hex.EncodeToString(ctxHash[:]) != p.contextSum {
			return fmt.Errorf("unexpected context digest at %#x", p.addr)
		}
		wordHash := sha256.Sum256(ctx[p.contextBack : p.contextBack+wordSize])
		if hex.EncodeToString(wordHash[:]) != p.wordSum {
			return fmt.Errorf("unexpected instruction digest at %#x", p.addr)
		}
		return nil
	}
	raw, ok := readExecCacheAt(files, p.addr, wordSize)
	if !ok {
		return fmt.Errorf("missing executable instruction at %#x", p.addr)
	}
	wordHash := sha256.Sum256(raw)
	if hex.EncodeToString(wordHash[:]) != p.wordSum {
		return fmt.Errorf("unexpected instruction digest at %#x", p.addr)
	}
	return nil
}

func saveDuoAlwaysFile(main, dir, id string) error {
	path := filepath.Join(dir, alwaysFile)
	// The decoder correction is optional. A verification miss must not
	// cancel firmware installation, CarPlay setup or container repairs.
	// Do report a failure to retire a stale overlay: the loader may use it.
	removeStale := func(err error) error {
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			return fmt.Errorf("remove stale Duo overlay after %v: %w", err, e)
		}
		fmt.Fprintf(os.Stderr, "fwprep: Duo always overlay skipped: %v\n", err)
		return nil
	}
	files := cacheMappingsFor(dir, filepath.Base(main))
	var out strings.Builder
	fmt.Fprintf(&out, "uuid %s\n", id)
	wordCount := 0
	for _, p := range duoAlwaysPatches {
		if err := checkDuoAlwaysPatch(files, p); err != nil {
			return removeStale(err)
		}
		for i, w := range p.words {
			fmt.Fprintf(&out, "%x %08x\n", p.addr+4*uint64(i), w)
			wordCount++
		}
	}
	out.WriteString("end\n")
	if old, err := os.ReadFile(path); err == nil && string(old) == out.String() {
		fmt.Fprintf(os.Stderr, "fwprep: Duo always overlay current (%d words)\n", wordCount)
		return nil
	}
	if err := writeFileAtomic(path, []byte(out.String())); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fwprep: Duo always overlay written (%d words)\n", wordCount)
	return nil
}

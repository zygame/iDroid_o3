// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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
	report := filepath.Join(dir, "idroid-avc-1533.log")
	if b, err := os.ReadFile(report); err == nil && strings.HasPrefix(string(b), "H264SW base=") && len(b) < 2048 {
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
			if sites <= 6 {
				// #2892 redirects a frame to a nearby equality check. Report
				// the local branch shape as well as a fingerprint, never raw image bytes.
				fmt.Fprintf(&detail, " pc=%#x context_sha256=%x", section.addr+uint64(i), sha256.Sum256(code[i-32:i+64]))
				for j := i; j < i+48; j += 4 {
					w := le.Uint32(code[j:])
					delta := int32(w<<8) >> 11
					switch {
					case w&0x7e000000 == 0x34000000:
						fmt.Fprintf(&detail, " cb%d@%d>%d", (w>>24)&1, j-i, j-i+int(delta))
					case w&0xff000010 == 0x54000000:
						fmt.Fprintf(&detail, " cond%d@%d>%d", w&15, j-i, j-i+int(delta))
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

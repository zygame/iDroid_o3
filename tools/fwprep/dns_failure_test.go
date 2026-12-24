// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/blacktop/go-plist"
)

// A cache repair error must not strand DNS ownership on a later boot.
func TestDNSOwnershipAfterCacheFailure(t *testing.T) {
	root := t.TempDir()
	xpc := filepath.Join(root, "System/Library/xpc")
	cache := filepath.Join(xpc, "launchd.plist")
	dns := filepath.Join(root, "usr/libexec/idroid-dns")
	broken := filepath.Join(root, "System/Library/Caches/com.apple.dyld/dyld_shared_cache_arm64e")
	for _, dir := range []string{xpc, filepath.Dir(dns), broken} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	jobs := map[string]any{mdnsJobKey: map[string]any{
		"Label": "com.apple.mDNSResponder",
		"MachServices": map[string]any{
			"com.apple.dnssd.service":         true,
			"com.apple.mDNSResponder.control": true,
		},
	}}
	doc := map[string]any{"LaunchDaemons": jobs}
	for _, path := range []string{cache, cache + ".orig"} {
		if err := writePlist(path, doc); err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.ReadFile(cache + ".orig")
	if err != nil {
		t.Fatal(err)
	}
	for _, present := range []bool{true, true, false, false, true} {
		if present {
			if err := os.WriteFile(dns, []byte("fixture"), 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Remove(dns); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := jobCmd([]string{"-root", root}); err == nil || !strings.Contains(err.Error(), filepath.Base(broken)) {
			t.Fatalf("cache repair failure not retained: %v", err)
		}
		raw, err := os.ReadFile(cache)
		if err != nil {
			t.Fatal(err)
		}
		var live map[string]any
		if _, err := plist.Unmarshal(raw, &live); err != nil {
			t.Fatal(err)
		}
		active := live["LaunchDaemons"].(map[string]any)
		mdns := active[mdnsJobKey].(map[string]any)["MachServices"].(map[string]any)
		bridge, installed := active[dnsJobKey].(map[string]any)
		claims, _ := bridge["MachServices"].(map[string]any)
		if installed != present || (mdns["com.apple.dnssd.service"] == true) == present ||
			(claims["com.apple.dnssd.service"] == true) != present || mdns["com.apple.mDNSResponder.control"] != true {
			t.Fatalf("wrong DNS owner with bridge present=%v", present)
		}
		backup, err := os.ReadFile(cache + ".orig")
		if err != nil || !bytes.Equal(backup, original) {
			t.Fatal("original cache changed", err)
		}
	}
}

// A firmware whose mDNSResponder job is absent, or carries no MachServices
// dictionary to take com.apple.dnssd.service from, still gets the DNS job:
// without it the daemon never runs and no log line says why.
func TestDNSJobWithoutMDNSResponderServices(t *testing.T) {
	for _, jobs := range []map[string]any{
		{},
		{mdnsJobKey: map[string]any{"Label": "com.apple.mDNSResponder"}},
	} {
		root := t.TempDir()
		dns := filepath.Join(root, "usr/libexec/idroid-dns")
		if err := os.MkdirAll(filepath.Dir(dns), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dns, []byte("fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
		if changed, err := ownJobs(root, jobs); err != nil || !changed {
			t.Fatalf("ownJobs = %v, %v; want a change", changed, err)
		}
		if changed, err := ownJobs(root, jobs); err != nil || changed {
			t.Fatalf("ownJobs again = %v, %v; want no change", changed, err)
		}
		bridge, ok := jobs[dnsJobKey].(map[string]any)
		if !ok || bridge["Label"] != "dev.idroid.dns" {
			t.Fatalf("dns job not registered: %v", jobs[dnsJobKey])
		}
		// And removing the binary removes the job again, services or none.
		if err := os.Remove(dns); err != nil {
			t.Fatal(err)
		}
		if changed, err := ownJobs(root, jobs); err != nil || !changed || jobs[dnsJobKey] != nil {
			t.Fatalf("dns job not removed with its binary: %v, %v", changed, err)
		}
		if changed, err := ownJobs(root, jobs); err != nil || changed {
			t.Fatalf("ownJobs again = %v, %v; want no change", changed, err)
		}
	}
}

// runEnsureOwnJobs captures fwprep's stderr lines, where the DNS outcome is said.
func runEnsureOwnJobs(t *testing.T, root string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	runErr := ensureOwnJobs(root)
	os.Stderr = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), runErr
}

// The DNS migration boundaries, through the old-cache refresh entry: installing the
// job is separate from removing mDNSResponder's declaration, missing is separate
// from unparseable, and no failure leaves a new stamp behind. Every case runs
// twice; the second run must rewrite neither the cache nor the stamp.
func TestDNSJobMigration(t *testing.T) {
	const control = "com.apple.mDNSResponder.control"
	const otherKey = "/System/Library/LaunchDaemons/com.example.other.plist"
	mdns := func(services map[string]any) map[string]any {
		job := map[string]any{"Label": "com.apple.mDNSResponder"}
		if services != nil {
			job["MachServices"] = services
		}
		return job
	}
	claiming := func() map[string]any {
		return map[string]any{"Label": "com.example.other",
			"MachServices": map[string]any{dnsService: true, "com.example.other": true}}
	}
	checkDNSJob := func(t *testing.T, jobs map[string]any) {
		t.Helper()
		job, ok := jobs[dnsJobKey].(map[string]any)
		if !ok {
			t.Fatalf("dns job missing: %#v", jobs[dnsJobKey])
		}
		if !reflect.DeepEqual(job["ProgramArguments"], []any{"/usr/libexec/idroid-dns"}) ||
			job["RunAtLoad"] != true || job["KeepAlive"] != true {
			t.Fatalf("dns job does not run the daemon from load: %#v", job)
		}
		if services, _ := job["MachServices"].(map[string]any); len(services) != 1 || services[dnsService] != true {
			t.Fatalf("dns job services = %#v", job["MachServices"])
		}
	}
	checkNoDNSJob := func(t *testing.T, jobs map[string]any) {
		t.Helper()
		if _, ok := jobs[dnsJobKey]; ok {
			t.Fatalf("dns job still present: %#v", jobs[dnsJobKey])
		}
	}
	servicesOf := func(t *testing.T, jobs map[string]any) map[string]any {
		t.Helper()
		job, ok := jobs[mdnsJobKey].(map[string]any)
		if !ok {
			t.Fatalf("mDNSResponder job = %#v", jobs[mdnsJobKey])
		}
		services, _ := job["MachServices"].(map[string]any)
		return services
	}
	const v1Stamp = "own-v1 dns=true loc=false size=0 mtime=0 ino=0\n"

	for _, tc := range []struct {
		name           string
		jobs           map[string]any
		binary         string // present, absent, nonexec, or libexec-file
		stamp          string
		writeFails     bool
		wantErr        bool
		cacheUnchanged bool
		logContains    string
		errContains    string
		check          func(t *testing.T, jobs map[string]any)
	}{
		{
			name:   "normal dictionary",
			jobs:   map[string]any{mdnsJobKey: mdns(map[string]any{dnsService: true, control: true})},
			binary: "present", logContains: "dns job verified",
			check: func(t *testing.T, jobs map[string]any) {
				checkDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s[control] != true || len(s) != 1 {
					t.Fatalf("mDNSResponder services = %#v, want only the control service kept", s)
				}
			},
		},
		{
			name:   "missing dictionary",
			jobs:   map[string]any{mdnsJobKey: mdns(nil)},
			binary: "present", logContains: "compatibility risk",
			check: func(t *testing.T, jobs map[string]any) {
				checkDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s != nil {
					t.Fatalf("MachServices fabricated: %#v", s)
				}
			},
		},
		{
			name:   "missing mDNSResponder job",
			jobs:   map[string]any{otherKey: map[string]any{"Label": "com.example.other"}},
			binary: "present", logContains: "compatibility risk",
			check: func(t *testing.T, jobs map[string]any) {
				checkDNSJob(t, jobs)
				if _, ok := jobs[mdnsJobKey]; ok {
					t.Fatal("mDNSResponder job fabricated")
				}
			},
		},
		{
			name: "MachServices wrong type",
			jobs: map[string]any{mdnsJobKey: map[string]any{
				"Label": "com.apple.mDNSResponder", "MachServices": "none"}},
			binary: "present", wantErr: true, errContains: "not a dictionary",
			check: checkNoDNSJob,
		},
		{
			name:        "mDNSResponder job wrong type",
			jobs:        map[string]any{mdnsJobKey: "none"},
			binary:      "present",
			wantErr:     true,
			errContains: "not a dictionary",
			check:       checkNoDNSJob,
		},
		{
			name: "third-party conflict",
			jobs: map[string]any{
				mdnsJobKey: mdns(map[string]any{dnsService: true, control: true}),
				otherKey:   claiming()},
			binary: "present", wantErr: true,
			logContains: "dns service conflict", errContains: otherKey,
			check: checkNoDNSJob,
		},
		{
			name:        "third-party conflict without mDNSResponder",
			jobs:        map[string]any{otherKey: claiming()},
			binary:      "present",
			wantErr:     true,
			logContains: "dns service conflict", errContains: otherKey,
			check: checkNoDNSJob,
		},
		{
			name:   "own-v1 stamp without DNS job",
			jobs:   map[string]any{mdnsJobKey: mdns(map[string]any{dnsService: true, control: true})},
			binary: "present", stamp: v1Stamp,
			check: func(t *testing.T, jobs map[string]any) {
				checkDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s[control] != true || len(s) != 1 {
					t.Fatalf("mDNSResponder services = %#v", s)
				}
			},
		},
		{
			name: "own-v1 stamp already correct",
			jobs: map[string]any{
				installerJobKey: installerJob(),
				dnsJobKey:       dnsJob(),
				mdnsJobKey:      mdns(map[string]any{control: true})},
			binary: "present", stamp: v1Stamp, cacheUnchanged: true,
			check: checkDNSJob,
		},
		{
			name: "binary removed, dictionary present",
			jobs: map[string]any{
				dnsJobKey:  dnsJob(),
				mdnsJobKey: mdns(map[string]any{control: true})},
			binary: "absent", logContains: "restored to mDNSResponder",
			check: func(t *testing.T, jobs map[string]any) {
				checkNoDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s[dnsService] != true || s[control] != true || len(s) != 2 {
					t.Fatalf("mDNSResponder services = %#v, want the service restored beside the control", s)
				}
			},
		},
		{
			name: "binary removed, dictionary missing",
			jobs: map[string]any{
				dnsJobKey:  dnsJob(),
				mdnsJobKey: mdns(nil)},
			binary: "absent",
			check: func(t *testing.T, jobs map[string]any) {
				checkNoDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s != nil {
					t.Fatalf("MachServices fabricated on uninstall: %#v", s)
				}
			},
		},
		{
			name: "binary removed, mDNSResponder missing",
			jobs: map[string]any{
				dnsJobKey: dnsJob(),
				otherKey:  map[string]any{"Label": "com.example.other"}},
			binary: "absent",
			check: func(t *testing.T, jobs map[string]any) {
				checkNoDNSJob(t, jobs)
				if _, ok := jobs[mdnsJobKey]; ok {
					t.Fatal("mDNSResponder job fabricated on uninstall")
				}
			},
		},
		{
			name:   "no binary and no job, nothing to restore from",
			jobs:   map[string]any{mdnsJobKey: mdns(map[string]any{control: true})},
			binary: "absent",
			check: func(t *testing.T, jobs map[string]any) {
				checkNoDNSJob(t, jobs)
				if s := servicesOf(t, jobs); s[control] != true || len(s) != 1 {
					t.Fatalf("service fabricated without an original basis: %#v", s)
				}
			},
		},
		{
			name:        "binary not executable",
			jobs:        map[string]any{mdnsJobKey: mdns(map[string]any{dnsService: true, control: true})},
			binary:      "nonexec",
			wantErr:     true,
			errContains: "not an executable file",
			check:       checkNoDNSJob,
		},
		{
			name:        "binary stat fails",
			jobs:        map[string]any{mdnsJobKey: mdns(map[string]any{dnsService: true, control: true})},
			binary:      "libexec-file",
			wantErr:     true,
			errContains: "stat idroid-dns",
			check:       checkNoDNSJob,
		},
		{
			name:       "cache write fails",
			jobs:       map[string]any{mdnsJobKey: mdns(map[string]any{dnsService: true, control: true})},
			binary:     "present",
			writeFails: true, wantErr: true, errContains: "injected cache write failure",
			check: checkNoDNSJob,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			xpc := filepath.Join(root, "System/Library/xpc")
			cache := filepath.Join(xpc, "launchd.plist")
			stampPath := filepath.Join(xpc, ".launchd.own")
			if err := os.MkdirAll(xpc, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := writePlist(cache, map[string]any{"LaunchDaemons": tc.jobs}); err != nil {
				t.Fatal(err)
			}
			switch tc.binary {
			case "present", "nonexec":
				dns := filepath.Join(root, "usr/libexec/idroid-dns")
				if err := os.MkdirAll(filepath.Dir(dns), 0o755); err != nil {
					t.Fatal(err)
				}
				mode := os.FileMode(0o755)
				if tc.binary == "nonexec" {
					mode = 0o644
				}
				if err := os.WriteFile(dns, []byte("fixture"), mode); err != nil {
					t.Fatal(err)
				}
			case "libexec-file":
				if err := os.MkdirAll(filepath.Join(root, "usr"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "usr/libexec"), []byte("fixture"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "absent":
			default:
				t.Fatalf("unknown binary state %q", tc.binary)
			}
			if tc.stamp != "" {
				if err := os.WriteFile(stampPath, []byte(tc.stamp), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			initialCache, err := os.ReadFile(cache)
			if err != nil {
				t.Fatal(err)
			}
			initialStat, err := os.Stat(cache)
			if err != nil {
				t.Fatal(err)
			}
			initialStamp, initialStampErr := os.ReadFile(stampPath)
			if tc.writeFails {
				// Injected, not a read-only directory: the tests may run as root.
				orig := writeLaunchdCacheFile
				writeLaunchdCacheFile = func(string, []byte) error {
					return errors.New("injected cache write failure")
				}
				t.Cleanup(func() { writeLaunchdCacheFile = orig })
			}

			var firstCache, firstStamp []byte
			var firstMtime = initialStat.ModTime()
			for run := range 2 {
				log, err := runEnsureOwnJobs(t, root)
				if tc.wantErr && err == nil {
					t.Fatalf("run %d: no error, log:\n%s", run, log)
				}
				if !tc.wantErr && err != nil {
					t.Fatalf("run %d: %v, log:\n%s", run, err, log)
				}
				if tc.errContains != "" && (err == nil || !strings.Contains(err.Error(), tc.errContains)) {
					t.Fatalf("run %d: error %v does not contain %q", run, err, tc.errContains)
				}
				if run == 0 && tc.logContains != "" && !strings.Contains(log, tc.logContains) {
					t.Fatalf("run %d: log does not contain %q:\n%s", run, tc.logContains, log)
				}
				cacheBytes, err := os.ReadFile(cache)
				if err != nil {
					t.Fatal(err)
				}
				stat, err := os.Stat(cache)
				if err != nil {
					t.Fatal(err)
				}
				stampBytes, stampErr := os.ReadFile(stampPath)
				if run == 0 {
					firstCache, firstStamp, firstMtime = cacheBytes, stampBytes, stat.ModTime()
					if tc.wantErr || tc.cacheUnchanged {
						if !bytes.Equal(cacheBytes, initialCache) || !stat.ModTime().Equal(initialStat.ModTime()) {
							t.Fatal("cache rewritten where it should have been left alone")
						}
					}
					if tc.wantErr {
						if (stampErr == nil) != (initialStampErr == nil) || !bytes.Equal(stampBytes, initialStamp) {
							t.Fatalf("failure left a new stamp %q, want the initial %q", stampBytes, initialStamp)
						}
					} else if stampErr != nil || !strings.HasPrefix(string(stampBytes), ownJobsStampVersion+" ") {
						t.Fatalf("stamp = %q, %v; want %s", stampBytes, stampErr, ownJobsStampVersion)
					}
				} else {
					if !bytes.Equal(cacheBytes, firstCache) || !stat.ModTime().Equal(firstMtime) {
						t.Fatal("second run rewrote the cache")
					}
					if !bytes.Equal(stampBytes, firstStamp) {
						t.Fatalf("second run rewrote the stamp: %q after %q", stampBytes, firstStamp)
					}
				}
			}
			var doc map[string]any
			raw, err := os.ReadFile(cache)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := plist.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			jobs, ok := doc["LaunchDaemons"].(map[string]any)
			if !ok {
				t.Fatalf("LaunchDaemons = %#v", doc["LaunchDaemons"])
			}
			tc.check(t, jobs)
		})
	}
}

// The first-build entry (pruneLaunchdCache, from the firmware's .orig) holds the same
// boundary: a conflict writes neither cache nor stamps, and a clean cache is stamped
// only after the read-back, then left alone.
func TestPruneDNSOwnershipStamps(t *testing.T) {
	const control = "com.apple.mDNSResponder.control"
	const otherKey = "/System/Library/LaunchDaemons/com.example.other.plist"
	setup := func(t *testing.T, jobs map[string]any) (root, cache string) {
		t.Helper()
		root = t.TempDir()
		xpc := filepath.Join(root, "System/Library/xpc")
		cache = filepath.Join(xpc, "launchd.plist")
		dns := filepath.Join(root, "usr/libexec/idroid-dns")
		for _, dir := range []string{xpc, filepath.Dir(dns)} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(dns, []byte("fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{cache, cache + ".orig"} {
			if err := writePlist(path, map[string]any{"LaunchDaemons": jobs}); err != nil {
				t.Fatal(err)
			}
		}
		return root, cache
	}
	mdns := map[string]any{"Label": "com.apple.mDNSResponder",
		"MachServices": map[string]any{dnsService: true, control: true}}

	t.Run("conflict", func(t *testing.T) {
		root, cache := setup(t, map[string]any{
			mdnsJobKey: mdns,
			otherKey: map[string]any{"Label": "com.example.other",
				"MachServices": map[string]any{dnsService: true}},
		})
		initial, err := os.ReadFile(cache)
		if err != nil {
			t.Fatal(err)
		}
		for run := range 2 {
			if err := pruneLaunchdCache(root); err == nil || !strings.Contains(err.Error(), otherKey) {
				t.Fatalf("run %d: prune error = %v, want the conflict named", run, err)
			}
			raw, err := os.ReadFile(cache)
			if err != nil || !bytes.Equal(raw, initial) {
				t.Fatal("conflicting prune rewrote the cache", err)
			}
			for _, stamp := range []string{".launchd.own", ".launchd.pruned"} {
				if _, err := os.Stat(filepath.Join(filepath.Dir(cache), stamp)); !os.IsNotExist(err) {
					t.Fatalf("run %d: %s left behind: %v", run, stamp, err)
				}
			}
		}
	})

	t.Run("clean", func(t *testing.T) {
		root, cache := setup(t, map[string]any{mdnsJobKey: mdns})
		if err := pruneLaunchdCache(root); err != nil {
			t.Fatal(err)
		}
		stamp, err := os.ReadFile(filepath.Join(filepath.Dir(cache), ".launchd.own"))
		if err != nil || !strings.HasPrefix(string(stamp), ownJobsStampVersion+" ") {
			t.Fatalf("stamp = %q, %v; want %s", stamp, err, ownJobsStampVersion)
		}
		raw, err := os.ReadFile(cache)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if _, err := plist.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		jobs := doc["LaunchDaemons"].(map[string]any)
		if err := verifyDNSOwnership(jobs, true); err != nil {
			t.Fatal(err)
		}
		if s := jobs[mdnsJobKey].(map[string]any)["MachServices"].(map[string]any); s[control] != true || len(s) != 1 {
			t.Fatalf("mDNSResponder services = %#v", s)
		}
		// Again: the pruned cache is current and is not rewritten.
		stat, err := os.Stat(cache)
		if err != nil {
			t.Fatal(err)
		}
		if err := pruneLaunchdCache(root); err != nil {
			t.Fatal(err)
		}
		again, err := os.ReadFile(cache)
		if err != nil || !bytes.Equal(again, raw) {
			t.Fatal("second prune rewrote the cache", err)
		}
		if stat2, err := os.Stat(cache); err != nil || !stat2.ModTime().Equal(stat.ModTime()) {
			t.Fatal("second prune touched the cache", err)
		}
	})
}

// A root stamped own-v2 by the build that wrote the stamp without reading the
// cache back can carry a duplicate declaration of com.apple.dnssd.service
// behind a stamp that matches the cache exactly. The stamp alone must not be
// trusted for such a root: it is rechecked, the conflict surfaces, and no new
// stamp is left behind.
func TestOwnV2StampIsRecheckedNotTrusted(t *testing.T) {
	const control = "com.apple.mDNSResponder.control"
	const otherKey = "/System/Library/LaunchDaemons/com.example.other.plist"
	root := t.TempDir()
	xpc := filepath.Join(root, "System/Library/xpc")
	cache := filepath.Join(xpc, "launchd.plist")
	dns := filepath.Join(root, "usr/libexec/idroid-dns")
	for _, dir := range []string{xpc, filepath.Dir(dns)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(dns, []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	jobs := map[string]any{
		installerJobKey: installerJob(),
		dnsJobKey:       dnsJob(),
		mdnsJobKey: map[string]any{"Label": "com.apple.mDNSResponder",
			"MachServices": map[string]any{control: true}},
		otherKey: map[string]any{"Label": "com.example.other",
			"MachServices": map[string]any{dnsService: true}},
	}
	if err := writePlist(cache, map[string]any{"LaunchDaemons": jobs}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	// The stamp the unverified migration would have written for this cache.
	stamp := strings.Replace(ownJobsStamp(root, st), ownJobsStampVersion, "own-v2", 1)
	stampPath := filepath.Join(xpc, ".launchd.own")
	if err := os.WriteFile(stampPath, []byte(stamp), 0o644); err != nil {
		t.Fatal(err)
	}
	initial, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	log, err := runEnsureOwnJobs(t, root)
	if err == nil || !strings.Contains(err.Error(), otherKey) {
		t.Fatalf("ensureOwnJobs = %v, log:\n%s; want the duplicate claimant named", err, log)
	}
	if raw, err := os.ReadFile(cache); err != nil || !bytes.Equal(raw, initial) {
		t.Fatal("conflicting cache was rewritten", err)
	}
	if got, err := os.ReadFile(stampPath); err != nil || string(got) != stamp {
		t.Fatalf("stamp = %q, %v; want the own-v2 stamp left as it was", got, err)
	}
}

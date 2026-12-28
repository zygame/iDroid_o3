// SPDX-License-Identifier: GPL-3.0-or-later

package dev.foldora.o3;

import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.RandomAccessFile;
import java.nio.channels.FileLock;
import java.nio.channels.OverlappingFileLockException;

/** What NetworkLink last wrote, even when the panel has since stopped. */
final class NetworkSummary {
    private NetworkSummary() { }

    static String ipv4(File file) {
        try {
            if (!file.isFile()) return "unavailable";
            // NetworkLink replaces the file on handover. Read the length and the
            // route from the same open file. All addresses share that route.
            try (RandomAccessFile in = new RandomAccessFile(file, "r")) {
                long bytes = in.length();
                if (bytes == 0) return "no IPv4 records";
                if (bytes % 16 != 0) return "invalid record";
                in.seek(8);  // skip the address and mask
                int gateway = in.readInt();
                int flags = in.readInt();
                // Transport bits require the known-transport marker. Only bit
                // zero describes the route, including in legacy 0/1 records.
                if ((flags & (2 | 8 | 16)) != 0 && (flags & 4) == 0) return "invalid record";
                if ((flags & 1) == 0) return gateway == 0 ? "none" : "invalid record";
                return gateway == 0 ? "direct" : "via gateway";
            }
        } catch (IOException | SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * How many DNS servers NetworkLink last published (network-dns, one a line), without
     * the addresses: none is a guest whose configd service names only idroid-dns's own
     * server, and a missing file is a publisher that never ran for this home.
     */
    static String dnsServers(File file) {
        try {
            if (!file.isFile()) return "unavailable";
            int count = 0;
            boolean line = false;
            try (InputStream in = new FileInputStream(file)) {
                for (int b; (b = in.read()) >= 0; ) {
                    if (b == '\n') {
                        if (line) count++;
                        line = false;
                    } else if (b != ' ' && b != '\t' && b != '\r') line = true;
                }
            }
            if (line) count++;
            return Integer.toString(count);
        } catch (IOException | SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * Whether NetworkLink's publisher lock is held. The kernel trusts the
     * published DNS servers and route only while it is (dns_publisher_alive),
     * so a count in network-dns with no lock held is a stale file the guest
     * is not using, however fresh it looks. Trying the lock is the test:
     * held by this process it overlaps, held by another it is refused, and
     * free it is taken and let go again at once.
     */
    static String publisherLock(File lockFile) {
        if (!lockFile.isFile()) return "unavailable";
        try (RandomAccessFile file = new RandomAccessFile(lockFile, "rw")) {
            FileLock lock;
            try {
                lock = file.getChannel().tryLock();
            } catch (OverlappingFileLockException e) {
                return "held";
            }
            if (lock == null) return "held";
            lock.release();
            return "not held";
        } catch (IOException | SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * When a published file was last written, as an age. NetworkLink confirms
     * an unchanged DNS list by touching network-dns rather than renaming a
     * copy over it, so the age is when the list was last confirmed, and the
     * lock above is what says whether the kernel trusts it at all.
     */
    static String writtenAgo(File file, long nowMillis) {
        try {
            if (!file.isFile()) return "unavailable";
            long seconds = (nowMillis - file.lastModified()) / 1000;
            return seconds < 0 ? "in the future" : seconds + "s ago";
        } catch (SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * The DNS daemon binary in the root, by size alone: which build of it the
     * guest has is otherwise invisible in a log, and a package built without
     * the iOS SDK carries an older one than its source says.
     */
    static String dnsProvider(File libexec) {
        File unified = new File(libexec, "idroid-daemon");
        File provider = unified.isFile() ? unified : new File(libexec, "idroid-dns");
        return provider.getName() + " (" + daemonBinary(provider) + ")";
    }

    static String daemonBinary(File file) {
        try {
            if (!file.isFile()) return "absent";
            return file.length() + " bytes";
        } catch (SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * The last DNS-layer evidence in ikernel.log's tail: the kernel's dns4
     * poll line (the daemon asking what servers to publish, and whether the
     * publisher lock and route let the kernel answer), its resolve4 outcome
     * counts, and the daemon's own last line. Counts and booleans only --
     * a line that is not plain printable ASCII of bounded length is dropped
     * rather than copied into a shared archive. No line at all is itself
     * the finding: the daemon never polled, or its binary predates the
     * logging and the kernel lines have not been seen either.
     */
    static String daemonEvidence(File log) {
        try {
            if (!log.isFile()) return "unavailable";
            long length = log.length();
            int tail = (int) Math.min(length, 1 << 20);
            byte[] bytes = new byte[tail];
            try (RandomAccessFile in = new RandomAccessFile(log, "r")) {
                in.seek(length - tail);
                in.readFully(bytes);
            }
            String dns4 = null, resolve4 = null, daemon = null;
            String[] lines = new String(bytes, java.nio.charset.StandardCharsets.UTF_8).split("\n");
            for (int idx = length > tail ? 1 : 0; idx < lines.length; idx++) {
                String text = lines[idx].trim();
                if (text.length() > 200) continue;
                boolean printable = true;
                for (int i = 0; i < text.length(); i++) {
                    char c = text.charAt(i);
                    if (c < 0x20 || c > 0x7e) { printable = false; break; }
                }
                if (!printable) continue;
                if (text.startsWith("ikernel: dns4:")) dns4 = text;
                else if (text.startsWith("ikernel: resolve4:")) resolve4 = text;
                else if (text.contains("] idroid-dns:")) daemon = text.substring(text.indexOf("] idroid-dns:") + 2);
                else if (text.startsWith("idroid-dns:")) daemon = text;
            }
            if (dns4 == null && resolve4 == null && daemon == null)
                return "none in ikernel.log tail";
            StringBuilder out = new StringBuilder();
            for (String part : new String[] {dns4, resolve4, daemon}) {
                if (part == null) continue;
                if (out.length() > 0) out.append("; ");
                out.append(part);
            }
            return out.toString();
        } catch (IOException | SecurityException e) {
            return "unavailable";
        }
    }

    /**
     * The last guest network check the user ran from Settings, as its stage
     * codes and age. The check itself is consent-gated (it sends the guest to
     * example.com), so a log archive only ever reports one already run; the
     * detailed line the guest helper writes is in ikernel.log. The file is
     * validated rather than copied: codes are the helper's alphabet and the
     * time a plain epoch, anything else is not a check result.
     */
    static String lastNetworkCheck(File file, long nowMillis) {
        try {
            if (!file.isFile()) return "none recorded";
            byte[] bytes = new byte[64];
            int n;
            try (InputStream in = new FileInputStream(file)) {
                n = in.read(bytes);
                if (n < 0 || in.read() >= 0) return "unavailable";
            }
            String text = new String(bytes, 0, n, java.nio.charset.StandardCharsets.US_ASCII).trim();
            String[] parts = text.split(" ");
            if (parts.length != 2 || !parts[0].matches("[+\\-DHSTB]{1,3}")) return "unavailable";
            long at = Long.parseLong(parts[1]);
            long seconds = (nowMillis - at) / 1000;
            if (at <= 0 || seconds < 0) return "unavailable";
            return parts[0] + ", " + seconds + "s ago";
        } catch (IOException | RuntimeException e) {
            return "unavailable";
        }
    }
}

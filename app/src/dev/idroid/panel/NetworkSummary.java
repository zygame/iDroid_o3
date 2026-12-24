// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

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
     * When a published file was last written, as an age: a network-dns older
     * than the boot beside a fresh network-v4 is either an unchanged server
     * list (NetworkLink does not rewrite those) or a publisher that stopped,
     * and the lock above is what tells those apart.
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
    static String daemonBinary(File file) {
        try {
            if (!file.isFile()) return "absent";
            return file.length() + " bytes";
        } catch (SecurityException e) {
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

// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.RandomAccessFile;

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
}

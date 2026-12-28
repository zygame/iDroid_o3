// SPDX-License-Identifier: GPL-3.0-or-later

package dev.foldora.o3;

import java.io.DataOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.nio.file.Files;

public final class NetworkSummaryTest {
    private static void check(File file, String expected) {
        String actual = NetworkSummary.ipv4(file);
        if (!expected.equals(actual)) throw new AssertionError(expected + " != " + actual);
    }

    private static void write(File file, int... words) throws Exception {
        try (DataOutputStream out = new DataOutputStream(new FileOutputStream(file))) {
            for (int word : words) out.writeInt(word);
        }
    }

    public static void main(String[] args) throws Exception {
        File file = Files.createTempFile("network-v4", ".bin").toFile();
        try {
            check(file, "no IPv4 records");
            int address = 0xc0000201, mask = 0xfffffffc, gateway = 0xc0000202;
            // Three equally sized snapshots. A zero gateway alone says nothing
            // about whether the network has a default route.
            write(file, address, mask, 0, 0);
            check(file, "none");
            write(file, address, mask, 0, 1);
            check(file, "direct");
            write(file, address, mask, gateway, 1);
            check(file, "via gateway");
            write(file, address, mask, gateway, 1, 0xc6336401, 0xffffff00, gateway, 1);
            check(file, "via gateway");
            // The upper 24 bits are the Linux interface index. The other
            // low bits describe the transport and cost, even without a route.
            write(file, address, mask, 0, 0x0707);  // Wi-Fi without cost information
            check(file, "direct");
            write(file, address, mask, gateway, 0x0727);
            check(file, "via gateway");
            write(file, address, mask, gateway, 0x076d);  // metered cellular
            check(file, "via gateway");
            write(file, address, mask, 0, 0x08a7);  // VPN over Wi-Fi with full default
            check(file, "direct");
            write(file, address, mask, 0, 0x08e4);  // split-tunnel VPN without full default
            check(file, "none");
            write(file, address, mask, 0, 0x08ed);  // metered VPN over cellular with full default
            check(file, "direct");
            write(file, address, mask, 0, 0xffffff2d);
            check(file, "direct");
            for (int flags : new int[]{0x20, 0x60, 0x0726, 0x076c, 0x80000000}) {
                write(file, address, mask, 0, flags);
                check(file, "none");
            }
            write(file, address, mask, gateway, 0x076c);
            check(file, "invalid record");
            write(file, address, mask, 0, 1, address);
            check(file, "invalid record");
            write(file, address, mask, gateway, 0);
            check(file, "invalid record");
            write(file, address, mask, 0, 2);
            check(file, "invalid record");
        } finally {
            Files.delete(file.toPath());
        }
        check(file, "unavailable");
        // Published DNS servers are counted, never named, in a shared log.
        File dns = Files.createTempFile("network-dns", ".txt").toFile();
        try {
            java.util.function.Consumer<String> writeDns = text -> {
                try { Files.write(dns.toPath(), text.getBytes(java.nio.charset.StandardCharsets.UTF_8)); }
                catch (Exception e) { throw new AssertionError(e); }
            };
            writeDns.accept("");
            if (!"0".equals(NetworkSummary.dnsServers(dns))) throw new AssertionError("empty dns");
            writeDns.accept("192.0.2.1\n");
            if (!"1".equals(NetworkSummary.dnsServers(dns))) throw new AssertionError("one dns");
            writeDns.accept("192.0.2.1\n2001:db8::1\n\n  \n");
            if (!"2".equals(NetworkSummary.dnsServers(dns))) throw new AssertionError("two dns");
            writeDns.accept("192.0.2.1");
            if (!"1".equals(NetworkSummary.dnsServers(dns))) throw new AssertionError("unterminated dns");
        } finally {
            Files.delete(dns.toPath());
        }
        if (!"unavailable".equals(NetworkSummary.dnsServers(dns))) throw new AssertionError("missing dns");
        // The publisher lock is what makes the published count trustworthy.
        File lock = Files.createTempFile("network-dns", ".lock").toFile();
        try {
            if (!"not held".equals(NetworkSummary.publisherLock(lock)))
                throw new AssertionError("free lock");
            try (java.io.RandomAccessFile held = new java.io.RandomAccessFile(lock, "rw")) {
                java.nio.channels.FileLock heldLock = held.getChannel().lock();
                if (heldLock == null || !"held".equals(NetworkSummary.publisherLock(lock)))
                    throw new AssertionError("held lock");
            }
            if (!"not held".equals(NetworkSummary.publisherLock(lock)))
                throw new AssertionError("released lock");
        } finally {
            Files.delete(lock.toPath());
        }
        if (!"unavailable".equals(NetworkSummary.publisherLock(lock)))
            throw new AssertionError("missing lock");
        // Ages and the daemon binary's size, never its contents.
        File libexec = Files.createTempDirectory("dns-provider").toFile();
        File legacy = new File(libexec, "idroid-dns");
        File unified = new File(libexec, "idroid-daemon");
        try {
            Files.write(legacy.toPath(), new byte[10]);
            if (!NetworkSummary.dnsProvider(libexec).equals("idroid-dns (10 bytes)")) throw new AssertionError();
            Files.write(unified.toPath(), new byte[42]);
            if (!NetworkSummary.dnsProvider(libexec).equals("idroid-daemon (42 bytes)")) throw new AssertionError();
        } finally {
            unified.delete();
            legacy.delete();
            libexec.delete();
        }
        File binary = Files.createTempFile("idroid-dns", "").toFile();
        try {
            Files.write(binary.toPath(), new byte[1234]);
            if (!"1234 bytes".equals(NetworkSummary.daemonBinary(binary)))
                throw new AssertionError("daemon size");
            long mtime = binary.lastModified();
            if (!"90s ago".equals(NetworkSummary.writtenAgo(binary, mtime + 90000)))
                throw new AssertionError("age");
            if (!"in the future".equals(NetworkSummary.writtenAgo(binary, mtime - 90000)))
                throw new AssertionError("future age");
        } finally {
            Files.delete(binary.toPath());
        }
        if (!"absent".equals(NetworkSummary.daemonBinary(binary)))
            throw new AssertionError("absent daemon");
        if (!"unavailable".equals(NetworkSummary.writtenAgo(binary, 0)))
            throw new AssertionError("missing age");
        // The last consented guest check: codes and age, validated.
        File last = Files.createTempFile("network-check", ".last").toFile();
        try {
            Files.write(last.toPath(), "++S 1000000\n".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
            if (!"++S, 60s ago".equals(NetworkSummary.lastNetworkCheck(last, 1060000)))
                throw new AssertionError("last check");
            for (String bad : new String[] {"", "++S", "++S soon", "xyz 1000000", "++++ 1000000",
                    "++S -5", "++S 2000000"}) {
                Files.write(last.toPath(), bad.getBytes(java.nio.charset.StandardCharsets.US_ASCII));
                if (!"unavailable".equals(NetworkSummary.lastNetworkCheck(last, 1060000)))
                    throw new AssertionError("bad last check: " + bad);
            }
        } finally {
            Files.delete(last.toPath());
        }
        if (!"none recorded".equals(NetworkSummary.lastNetworkCheck(last, 1060000)))
            throw new AssertionError("no last check");
        // DNS daemon evidence: the last kernel/daemon lines, bounded and
        // printable, never an address or a name the guest asked for.
        File log = Files.createTempFile("ikernel", ".log").toFile();
        try {
            Files.write(log.toPath(), ("ikernel: wifi: on\n"
                    + "ikernel: dns4: guest poll publisher=not-held route-match=1 servers=0\n"
                    + "[tag] [pid 42 fd 2] idroid-dns: published en0 service up=1 router=1 dns_servers=2\n"
                    + "ikernel: dns4: guest poll publisher=held route-match=1 servers=1\n"
                    + "ikernel: resolve4: queries=64 answered=60 empty=4 via-android=64 via-udp=0 last=answered\n")
                    .getBytes(java.nio.charset.StandardCharsets.UTF_8));
            String evidence = NetworkSummary.daemonEvidence(log);
            if (!evidence.contains("publisher=held") || evidence.contains("not-held")
                    || !evidence.contains("queries=64")
                    || !evidence.contains("; idroid-dns: published en0")
                    || evidence.contains("[pid 42"))
                throw new AssertionError("daemon evidence: " + evidence);
            // Log larger than the 1 MiB tail: the partial first line at the seek boundary is skipped.
            byte[] pad = new byte[(1 << 20) + 128];
            java.util.Arrays.fill(pad, (byte) 'x');
            byte[] tail = ("\nikernel: dns4: guest poll publisher=held route-match=1 servers=2\n")
                    .getBytes(java.nio.charset.StandardCharsets.UTF_8);
            java.io.ByteArrayOutputStream big = new java.io.ByteArrayOutputStream();
            big.write(pad);
            big.write("ikernel: dns4: truncated-head".getBytes(java.nio.charset.StandardCharsets.UTF_8));
            big.write(tail);
            Files.write(log.toPath(), big.toByteArray());
            String bigEvidence = NetworkSummary.daemonEvidence(log);
            if (!"ikernel: dns4: guest poll publisher=held route-match=1 servers=2".equals(bigEvidence))
                throw new AssertionError("truncated tail evidence: " + bigEvidence);
            // Partial first line that happens to start with the prefix right at the seek boundary.
            byte[] exactPad = new byte[10];
            java.util.Arrays.fill(exactPad, (byte) 'a');
            String boundaryLine = "ikernel: dns4: partial-first-line\n";
            String goodLine = "ikernel: resolve4: queries=1 answered=1 empty=0 via-android=1 via-udp=0 last=answered\n";
            byte[] body = (boundaryLine + goodLine).getBytes(java.nio.charset.StandardCharsets.UTF_8);
            byte[] full = new byte[(1 << 20) + 10];
            java.util.Arrays.fill(full, (byte) 'z');
            System.arraycopy(body, 0, full, full.length - (1 << 20), body.length);
            Files.write(log.toPath(), full);
            String boundaryEvidence = NetworkSummary.daemonEvidence(log);
            if (boundaryEvidence.contains("partial-first-line") || !boundaryEvidence.contains("queries=1"))
                throw new AssertionError("boundary line not skipped: " + boundaryEvidence);
            Files.write(log.toPath(), "ikernel: wifi: on\n".getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (!"none in ikernel.log tail".equals(NetworkSummary.daemonEvidence(log)))
                throw new AssertionError("no daemon evidence");
        } finally {
            Files.delete(log.toPath());
        }
        if (!"unavailable".equals(NetworkSummary.daemonEvidence(log)))
            throw new AssertionError("missing log evidence");
        System.out.println("NetworkSummaryTest passed");
    }
}

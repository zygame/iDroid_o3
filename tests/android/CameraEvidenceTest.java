// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

public class CameraEvidenceTest {
    public static void main(String[] args) {
        String result = CameraEvidence.summarize(
                "ikernel: camera-provider open pid 4 (/usr/libexec/cameracaptured) flags 0 -> errno 2\n"
                + "ikernel: camera-provider open pid 4 (/usr/libexec/cameracaptured) flags 0 -> fd 9\n"
                + "ikernel: camera-provider open pid 3 (other) flags 0 -> fd 4\n"
                + "ikernel: camera-provider mmap pid 4 prot 5 exec flags 2\n"
                + "ikernel: camera-provider mmap pid 4 -> errno 12\n"
                + "ikernel: camera-provider mmap pid 4 prot 5 exec flags 2\n"
                + "ikernel: camera-provider mapped pid 4 fd 9 data -> 0x1000\n"
                + "ikernel: camera-provider mapped pid 4 fd 9 exec -> 0x2000\n"
                + "ikernel: camera stream open pid 4 stream 5 -> errno 13\n"
                + "ikernel: camera-ipc recv pid 4 from 5 result 0\n"
                + "ikernel: camera-ipc recv pid 4 from 6 result 0x1\n");
        for (String expected : new String[]{"open ok/error=1/1", "exec mapped/requested=1/2",
                "stream open ok/error=0/1", "received (logged)=1"})
            if (!result.contains(expected)) throw new AssertionError(result);
    }
}

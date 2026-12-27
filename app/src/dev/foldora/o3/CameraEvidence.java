// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

// Count only completed operations. A mapping request may fail before the kernel
// calls mmap, and a successful executable mapping does not prove initialization.
final class CameraEvidence {
    static String summarize(String log) {
        int apps = 0, starts = 0, crashes = 0, ended = 0, received = 0;
        int opened = 0, refused = 0, mapped = 0, stream = 0, failed = 0;
        int requests = 0, stdio = 0, segv = 0;
        for (String raw : log.split("\n")) {
            String line = raw.endsWith("\r") ? raw.substring(0, raw.length() - 1) : raw;
            if (line.startsWith("ikernel: Camera.app start pid ")) apps++;
            else if (line.startsWith("ikernel: cameracaptured start pid ")) starts++;
            else if (line.startsWith("ikernel: guest fault (/usr/libexec/cameracaptured pid ")
                    && line.contains("): signal 11 ")) segv++;
            else if (line.contains("guest breakpoint (brk) (/usr/libexec/cameracaptured")) crashes++;
            else if (line.contains("(/usr/libexec/cameracaptured") && line.contains("ended")) ended++;
            else if (line.startsWith("ikernel: camera-ipc recv ") && line.endsWith(" result 0")) received++;
            else if (line.startsWith("ikernel: camera-provider open pid ")
                    && line.contains("(/usr/libexec/cameracaptured)")) {
                if (line.contains(" -> fd ")) opened++;
                else if (line.contains(" -> errno ")) refused++;
            } else if (line.startsWith("ikernel: camera-provider mmap pid ") && line.contains(" exec ")) requests++;
            else if (line.startsWith("ikernel: camera-provider mapped pid ") && line.contains(" exec -> ")) mapped++;
            else if (line.startsWith("[cameracaptured fd ")) stdio++;
            else if (line.startsWith("ikernel: camera stream open pid ")) {
                if (line.contains(" -> fd ")) stream++;
                else if (line.contains(" -> errno ")) failed++;
            }
        }
        return starts + " starts, " + crashes + " brk crashes, " + ended + " other exits"
                + ", signal11=" + segv + "; Camera.app starts=" + apps + ", Camera.app IPC received (logged)=" + received
                + "; provider open ok/error=" + opened + "/" + refused
                + ", exec mapped/requested=" + mapped + "/" + requests
                + ", stdio=" + stdio + ", stream open ok/error=" + stream + "/" + failed;
    }
}

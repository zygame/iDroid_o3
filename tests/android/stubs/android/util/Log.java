// SPDX-License-Identifier: GPL-3.0-or-later
package android.util;

// android.jar throws on the host. Keep the camera gate diagnostics visible in CI.
public final class Log {
    public static int i(String tag, String message) {
        System.out.println(tag + ": " + message);
        return 0;
    }
}

// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

/** Main-thread policy. Static pictures alone never trigger recovery. */
final class DuoRecovery {
    private long frames, first, last, cooldown;
    private int downs;

    boolean stalled(long now, long count) {
        if (count <= 0 || count != frames || now < last || now - last > 4000) {
            frames = count;
            downs = 0;
        }
        last = now;
        if (count <= 0 || now < cooldown) return false;
        if (downs++ == 0) first = now;
        if (downs < 4 || now - first < 3000) return false;
        cooldown = now + 15000;
        downs = 0;
        return true;
    }

    void reset() {
        downs = 0;
        cooldown = 0;
    }

    // Restrict the scheduling experiment to a normal, uncapped GPU boot.
    static boolean interactiveBoot(boolean safe, boolean cpu, boolean custom, boolean program,
                                   boolean auto, boolean saver, int thermal, int api) {
        return !safe && !cpu && !custom && !program && auto && !saver && thermal < 2 && api >= 33;
    }

    static long checkDelay(int request, float actual) {
        return actual >= request - 1 ? 8000 : 3000;
    }

    // A 60 Hz app override can persist after LTPO ramps back up. Verify recovery
    // with four consecutive app vsync intervals, never just a requested mode.
    static int fasterCadence(long shortest, long longest, int request, float live, float ceiling) {
        if (shortest <= 0 || longest < shortest || longest > 16_000_000L ||
                longest - shortest > shortest / 10) return 0;
        int hz = Math.round(2_000_000_000f / (shortest + longest));
        return hz > live * 1.125f && hz <= request + 1 && hz <= ceiling + 1
                ? Math.min(hz, request) : 0;
    }
}

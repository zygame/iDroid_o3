// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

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

    // Sample continuous motion as well as repeated presses. Keep this
    // diagnostic independent from the input resync threshold and cooldown.
    private long probeFirst, probeLast, probeFrames;
    private int samples;

    boolean diagnose(long now, long count) {
        if (count <= 0 || count != probeFrames || now < probeLast || now - probeLast > 1500) {
            probeFrames = count;
            samples = 0;
        }
        probeLast = now;
        if (count <= 0) return false;
        if (samples++ == 0) probeFirst = now;
        if (samples < 3 || now - probeFirst < 2000) return false;
        samples = 0;
        return true;
    }

    private long pending, pendingFrames, pendingSince, pendingLast, retried;

    // Require repeated interaction on the same unfinished swap. Do not replay touches.
    boolean retryPending(long now, long count, long begin) {
        if (begin == 0 || count <= 0 || begin != pending || count != pendingFrames
                || now < pendingLast || now - pendingLast > 4000) {
            pending = begin;
            pendingFrames = count;
            pendingSince = now;
        }
        pendingLast = now;
        if (begin == 0 || count <= 0 || begin == retried || now < cooldown
                || now - pendingSince < 2000) return false;
        retried = begin;
        cooldown = now + 15000;
        downs = 0;
        return true;
    }

    void reset() {
        pending = retried = 0;
        samples = 0;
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

    // A sustained drag may have no new ACTION_DOWN. Limit the extra work
    // to occasional probes; never infer a higher rate from a vote alone.
    static long interactionDelay(int request, float actual, boolean interactive) {
        if (!interactive) return checkDelay(request, actual);
        return actual >= request - 1 ? 4000 : 1500;
    }

    // A fixed mode id overrides the numeric rate on Android. On a verified
    // fallback let the system choose a compatible mode for the inner panel.
    static int windowMode(int best, boolean retry, boolean interactive, boolean inner, int hz) {
        return retry && interactive && inner && hz >= 115 ? 0 : best;
    }

    // The panels have independent mode IDs. Retrying one must not suppress the
    // other after a fold. Preserve the control boot's inner-only behavior.
    static final class RateRetry {
        private long innerAfter, coverAfter;

        boolean allow(long now, boolean inner, boolean interactive, int request,
                      float live, float ceiling, long min, long max) {
            if ((!inner && !interactive) || now < (inner ? innerAfter : coverAfter)
                    || !stableFallback(request, live, ceiling, min, max)) return false;
            if (inner) innerAfter = now + 10_000;
            else coverAfter = now + 10_000;
            return true;
        }
    }

    static boolean stableFallback(int request, float live, float ceiling, long min, long max) {
        return request >= 115 && ceiling >= request - 1 && live >= 55 && live < 65
                && min >= 15_500_000 && max >= min && max <= 17_800_000;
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

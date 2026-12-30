// SPDX-License-Identifier: GPL-3.0-or-later

package dev.foldora.o3;

import java.util.Locale;

final class CadenceRates {
    // DisplayLink.cadenceCountsNative returns session, generation, hinge epoch,
    // shown panel, visible SwapBegin count, distinct present fences and missing fences.
    static String line(long[] prev, long[] next, long nanos, boolean delivered) {
        if (prev == null || next == null || nanos <= 0) return null;
        for (int i = 0; i < 4; ++i) if (prev[i] != next[i]) return null;
        long begins = next[4] - prev[4], glass = next[5] - prev[5];
        if (begins < 0 || glass < 0) return null;
        double seconds = nanos / 1_000_000_000.0;
        String shown = next[6] != prev[6] || (delivered && glass == 0)
                ? "--" : Long.toString(Math.round(glass / seconds));
        return String.format(Locale.US, "Begin %d | Glass %s fps", Math.round(begins / seconds), shown);
    }
}

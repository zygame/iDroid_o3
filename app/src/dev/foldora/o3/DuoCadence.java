// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import android.content.Context;
import java.io.File;

/** Preferences are sampled once per Duo GPU boot. A pending choice never changes a live guest. */
enum DuoCadence {
    A(R.string.duo_cadence_a), B(R.string.duo_cadence_b), C(R.string.duo_cadence_c),
    D(R.string.duo_cadence_d), E(R.string.duo_cadence_e);

    static final String SCALE = "duo_inner_85";
    static volatile boolean reduced;
    static final int[] SMALL = {1707, 2424};

    static final String VOTE = "duo_vote_renew";
    private static final String PREF = "duo_cadence";
    static volatile boolean strongVote;
    private static final int[] samples = new int[4];
    private static int request, reported;
    private static long shortest, longest;

    // The system log can rotate away long before export. Retain summaries
    // of the existing four-gap probes, not an always-on frame callback.
    static synchronized void sample(int hz, float live, long min, long max) {
        request = hz;
        reported = Math.round(live);
        shortest = min;
        longest = max;
        int observed = min > 0 && max >= min && max - min <= min / 10
                ? Math.round(2_000_000_000f / (min + max)) : 0;
        samples[Math.abs(observed - 120) <= 2 ? 0 : Math.abs(observed - 90) <= 2 ? 1
                : Math.abs(observed - 60) <= 2 ? 2 : 3]++;
    }

    static synchronized String summary() {
        return "\n- Duo inner85=" + reduced + "\n- Duo app VSync probes 120/90/60/other=" + samples[0] + "/" + samples[1] + "/"
                + samples[2] + "/" + samples[3] + " last_request=" + request + " last_reported="
                + reported + " last_gap_ns=" + shortest + ".." + longest;
    }
    final int label;

    DuoCadence(int label) { this.label = label; }

    static DuoCadence selected(Context c) {
        try { return valueOf(WatchSettings.string(c, PREF, "A")); }
        catch (IllegalArgumentException e) { return A; }
    }

    void save(Context c) {
        c.getSharedPreferences("panel", Context.MODE_PRIVATE).edit().putString(PREF, name()).apply();
    }

    int bootHz(int allowed) {
        return this == B ? Math.min(90, allowed) : allowed;
    }

    static String prepare(File home, DuoCadence trial) {
        reduced = false;
        strongVote = false;
        synchronized (DuoCadence.class) {
            java.util.Arrays.fill(samples, 0);
            request = reported = 0;
            shortest = longest = 0;
        }
        if (!DisplayLink.LOADED) return null;
        File f = new File(home, ".duo-cadence-1524");
        // A stale mapping in a finishing process must never see a truncated file.
        String path = trial != null && (!f.exists() || f.delete()) ? f.getAbsolutePath() : null;
        return DisplayLink.beginCadence(path, trial == null ? 0 : trial.ordinal()) ? path : null;
    }
}

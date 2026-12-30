// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import android.content.Context;
import java.io.File;

/** Preferences are sampled once per Duo GPU boot. A pending choice never changes a live guest. */
enum DuoCadence {
    // Keep the native IDs stable when removing choices. Ordinals only index the dialog.
    A(R.string.duo_cadence_a, 0), E(R.string.duo_cadence_e, 4),
    G(R.string.duo_cadence_g, 6), H(R.string.duo_cadence_h, 7), I(R.string.duo_cadence_i, 8);

    private static final String PREF = "duo_cadence";
    private static final int[] samples = new int[4];
    private static int request, reported, renewals;
    private static volatile boolean interactive;

    static boolean interactive() { return interactive; }
    static synchronized void noteRenewal() { renewals++; }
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
        return "\n- Duo app VSync probes 120/90/60/other=" + samples[0] + "/" + samples[1] + "/"
                + samples[2] + "/" + samples[3] + " last_request=" + request + " last_reported="
                + reported + " last_gap_ns=" + shortest + ".." + longest + " layer_renewals=" + renewals;
    }
    final int label;
    final int id;

    DuoCadence(int label, int id) {
        this.label = label;
        this.id = id;
    }

    static DuoCadence selected(Context c) {
        String saved = WatchSettings.string(c, PREF, "A");
        if ("G".equals(saved)) return G;
        if ("H".equals(saved)) return H;
        if ("I".equals(saved)) return I;
        // F extended E. Retain its touch scheduling, drop the per-swap placement.
        return "E".equals(saved) || "F".equals(saved) ? E : A;
    }

    void save(Context c) {
        c.getSharedPreferences("panel", Context.MODE_PRIVATE).edit().putString(PREF, name()).apply();
    }

    static final String HISTORY = ".duo-cadence-1524";

    static String prepare(File home, DuoCadence trial) {
        synchronized (DuoCadence.class) {
            java.util.Arrays.fill(samples, 0);
            request = reported = renewals = 0;
            interactive = false;
            shortest = longest = 0;
        }
        if (!DisplayLink.LOADED) return null;
        File f = new File(home, HISTORY);
        // A stale mapping in a finishing process must never see a truncated file.
        String path = trial != null && (!f.exists() || f.delete()) ? f.getAbsolutePath() : null;
        if (!DisplayLink.beginCadence(path, trial == null ? 0 : trial.id)) return null;
        interactive = path != null && trial != A;
        return path;
    }
}

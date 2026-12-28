// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

public final class DuoHingeStateTest {
    private static void eq(float actual, float expected, String what) {
        if (actual != expected) {
            throw new AssertionError(what + ": expected " + expected + ", got " + actual);
        }
    }

    private static void check(boolean cond, String what) {
        if (!cond) throw new AssertionError(what);
    }

    public static void main(String[] args) {
        // 1. Uninitialized readings.
        DuoHingeState s = new DuoHingeState();
        eq(s.told(true), 180f, "uninitialized inner");
        check(s.isFlat(), "uninitialized inner is flat");
        eq(s.told(false), 0f, "uninitialized outer");
        check(!s.isFlat(), "uninitialized outer is not flat");

        // 2. Unfolded launch at physical 180..155 stays 180 (flat).
        for (int raw = 180; raw >= 155; raw--) {
            DuoHingeState launch = new DuoHingeState();
            eq(launch.told(true), 180f, "launch initial inner");
            launch.onAngle(raw);
            eq(launch.told(true), 180f, "launch raw=" + raw);
            check(launch.isFlat(), "launch raw=" + raw + " stays flat");
        }

        // 3. Unfolded launch bent at 140 enters Book pose (< 175), opening to 160 snaps to 180.
        DuoHingeState bent = new DuoHingeState();
        bent.onAngle(140f);
        float bentTold = bent.told(true);
        check(bentTold >= DuoHingeState.INNER_FROM && bentTold <= DuoHingeState.INNER_PARTIAL_MAX,
                "bent 140 told in partial range: " + bentTold);
        check(!bent.isFlat(), "bent 140 is not flat");
        bent.onAngle(159f);
        float open159 = bent.told(true);
        check(open159 >= DuoHingeState.INNER_FROM && open159 <= DuoHingeState.INNER_PARTIAL_MAX,
                "opening at 159 stays <= 174: " + open159);
        check(!bent.isFlat(), "opening at 159 not flat yet");
        bent.onAngle(160f);
        eq(bent.told(true), 180f, "opening at 160 snaps to flat 180");
        check(bent.isFlat(), "opening at 160 is flat");

        // 4. Full hysteresis cycle around FLAT_LEAVE (155) and FLAT_ENTER (160).
        DuoHingeState h = new DuoHingeState();
        h.onAngle(180f);
        eq(h.told(true), 180f, "start flat 180");
        for (int raw = 179; raw >= 155; raw--) {
            h.onAngle(raw);
            eq(h.told(true), 180f, "closing stays flat at " + raw);
            check(h.isFlat(), "still flat at " + raw);
        }
        h.onAngle(154f);
        float left = h.told(true);
        check(left < 175f && left >= DuoHingeState.INNER_FROM, "left flat at 154: " + left);
        check(!h.isFlat(), "not flat at 154");
        for (int raw = 155; raw <= 159; raw++) {
            h.onAngle(raw);
            float t = h.told(true);
            check(t <= DuoHingeState.INNER_PARTIAL_MAX, "re-opening stays partial at " + raw + ": " + t);
            check(!h.isFlat(), "no chatter back to flat at " + raw);
        }
        h.onAngle(160f);
        eq(h.told(true), 180f, "re-enters flat at 160");
        check(h.isFlat(), "flat again at 160");

        // 5. Fast fold stale-sensor guard: 175 while switching inner -> outer must not poison closesAt.
        DuoHingeState fastFold = new DuoHingeState();
        fastFold.onAngle(175f);
        eq(fastFold.told(true), 180f, "fast fold starts unfolded");
        fastFold.told(false);
        eq(fastFold.closesAt(), DuoHingeState.DEFAULT_CLOSES_AT, "stale 175 does not poison closesAt");

        // 6. Fast unfold stale-sensor guard: 0 while switching outer -> inner must not poison opensAt.
        DuoHingeState fastOpen = new DuoHingeState();
        fastOpen.onAngle(0f);
        eq(fastOpen.told(false), 0f, "fast unfold starts folded");
        fastOpen.told(true);
        eq(fastOpen.opensAt(), DuoHingeState.DEFAULT_OPENS_AT, "stale 0 does not poison opensAt");

        // 7. Legitimate slow fold (25) and slow unfold (90) update calibration.
        DuoHingeState cal = new DuoHingeState();
        cal.onAngle(170f);
        eq(cal.told(true), 180f, "cal start inner");
        cal.onAngle(25f);
        eq(cal.told(false), Math.round(25f * DuoHingeState.OUTER_TO / DuoHingeState.DEFAULT_OPENS_AT),
                "cal switch to outer at 25");
        eq(cal.closesAt(), 25f, "closesAt learned 25");
        cal.onAngle(90f);
        cal.told(true);
        eq(cal.opensAt(), 90f, "opensAt learned 90");

        // Boundary check on calibration ranges.
        DuoHingeState bounds = new DuoHingeState();
        bounds.onAngle(10f);
        bounds.told(false);
        bounds.onAngle(150f);
        bounds.told(true);
        eq(bounds.opensAt(), 150f, "opensAt accepts 150");
        bounds.onAngle(80f);
        bounds.told(false);
        eq(bounds.closesAt(), 80f, "closesAt accepts 80");
        bounds.onAngle(151f);
        bounds.told(true);
        eq(bounds.opensAt(), 150f, "opensAt rejects 151");
        bounds.onAngle(81f);
        bounds.told(false);
        eq(bounds.closesAt(), 80f, "closesAt rejects 81");

        // 8. Full 0 -> 180 sweep: outer 0..84, inner 86..174 up to 159, 180 at 160..180, never (174, 180).
        DuoHingeState sweep = new DuoHingeState();
        for (int raw = 0; raw <= 180; raw++) {
            sweep.onAngle(raw);
            float outer = sweep.told(false);
            check(outer >= 0f && outer <= DuoHingeState.OUTER_TO, "outer range at " + raw + ": " + outer);
        }
        sweep.reset();
        sweep.onAngle(0f);
        sweep.told(true);
        for (int raw = 0; raw <= 180; raw++) {
            sweep.onAngle(raw);
            float inner = sweep.told(true);
            check(!(inner > DuoHingeState.INNER_PARTIAL_MAX && inner < 180f),
                    "forbidden gap angle at raw=" + raw + ": " + inner);
            if (raw <= 159) {
                check(inner >= DuoHingeState.INNER_FROM && inner <= DuoHingeState.INNER_PARTIAL_MAX,
                        "inner partial range at raw=" + raw + ": " + inner);
            } else {
                eq(inner, 180f, "inner flat at raw=" + raw);
            }
        }

        // 9. reset(), NaN ignore, and clamping to [0, 180].
        cal.reset();
        eq(cal.rawDegrees(), -1f, "reset clears rawDegrees");
        check(cal.isFlat(), "reset restores flat");
        eq(cal.closesAt(), 25f, "reset preserves closesAt");
        eq(cal.opensAt(), 90f, "reset preserves opensAt");
        check(!cal.onAngle(Float.NaN), "NaN ignored");
        check(cal.onAngle(-12.4f), "negative accepted and clamped");
        eq(cal.rawDegrees(), 0f, "negative clamped to 0");
        check(!cal.onAngle(-5f), "duplicate clamped 0 ignored");
        check(cal.onAngle(205.2f), "above 180 accepted and clamped");
        eq(cal.rawDegrees(), 180f, "above 180 clamped to 180");
    }
}

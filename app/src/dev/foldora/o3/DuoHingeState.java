// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

/**
 * Pure hinge angle mapping, flat-zone hysteresis, and screen-switch calibration for iPhone Duo.
 *
 * <p>SpringBoard's pose provider keeps fold avoidance active (putting split-view apps into a
 * 50/50 Book layout) whenever the reported angle drops below 175 degrees, and real Android
 * foldables often rest between 160 and 179 degrees when unfolded flat. This state machine snaps
 * unfolded readings at or above {@link #FLAT_ENTER} to 180 degrees with hysteresis down to
 * {@link #FLAT_LEAVE}, maps intentionally bent angles linearly below 175 degrees, and bounds
 * learned switch angles so stale readings during fast folds cannot compress the unfolded range.
 */
final class DuoHingeState {
    /** SpringBoard's swap (swapDegreesForContinuousLiveStyle), and the angles told either side of it. */
    static final float SWAP = 85f, OUTER_TO = SWAP - 1f, INNER_FROM = SWAP + 1f;
    static final float FLAT_ENTER = 160f;
    static final float FLAT_LEAVE = 155f;
    static final float INNER_PARTIAL_MAX = 174f;
    static final float MIN_CLOSES_AT = 1f, MAX_CLOSES_AT = 80f;
    static final float MIN_OPENS_AT = 20f, MAX_OPENS_AT = 150f;
    static final float DEFAULT_OPENS_AT = 85f, DEFAULT_CLOSES_AT = 20f;

    private float degrees = -1f;
    private float opensAt = DEFAULT_OPENS_AT;
    private float closesAt = DEFAULT_CLOSES_AT;
    private int lastScreen = -1;
    private boolean flat = true;

    void reset() {
        degrees = -1f;
        lastScreen = -1;
        flat = true;
    }

    boolean onAngle(float rawDegrees) {
        if (Float.isNaN(rawDegrees)) return false;
        float d = Math.max(0f, Math.min(180f, Math.round(rawDegrees)));
        if (d == degrees) return false;
        degrees = d;
        return true;
    }

    float rawDegrees() {
        return degrees;
    }

    boolean isFlat() {
        return flat;
    }

    float opensAt() {
        return opensAt;
    }

    float closesAt() {
        return closesAt;
    }

    float told(boolean inner) {
        int screen = inner ? 1 : 0;
        if (degrees < 0f) {
            lastScreen = screen;
            flat = inner;
            return inner ? 180f : 0f;
        }
        if (lastScreen >= 0 && screen != lastScreen) {
            if (screen == 1) {
                if (degrees >= MIN_OPENS_AT && degrees <= MAX_OPENS_AT) opensAt = degrees;
            } else {
                if (degrees >= MIN_CLOSES_AT && degrees <= MAX_CLOSES_AT) closesAt = degrees;
            }
        }
        lastScreen = screen;
        if (inner) {
            if (flat) {
                if (degrees < FLAT_LEAVE) flat = false;
            } else {
                if (degrees >= FLAT_ENTER) flat = true;
            }
            if (flat) return 180f;
            if (degrees <= closesAt) return INNER_FROM;
            return Math.min(INNER_PARTIAL_MAX,
                    Math.round(INNER_FROM + (degrees - closesAt) * (INNER_PARTIAL_MAX - INNER_FROM) / (FLAT_ENTER - closesAt)));
        }
        flat = false;
        if (degrees >= opensAt) return OUTER_TO;
        return Math.round(degrees * OUTER_TO / opensAt);
    }
}

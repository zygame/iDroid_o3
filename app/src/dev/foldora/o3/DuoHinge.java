// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import android.content.Context;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;

/**
 * The foldable's own hinge, for an iPhone Duo's (Sensor.TYPE_HINGE_ANGLE, Android 11 and later:
 * degrees, 0 shut and 180 flat). SpringBoard plays the Duo's fold transition by the angle
 * (SBFDevicePosePTSettings' defaults): opening begins past 5 degrees and closing below 175,
 * and the picture moves from one panel to the other at 85, the panel it leaves dimming to
 * black on the way. The Android foldable shows one screen at a time and moves to the other at
 * angles of its own (a Xiaomi 18 Fold: the unfolded screen from about 85 degrees opening, the
 * folded one below about 20 closing). DuoHingeState stretches the physical angle so iOS reaches
 * its swap where Android moves to the other screen, snaps unfolded readings at or above flat to
 * 180 degrees with hysteresis so Android hinge tolerances do not leave split-view apps in Book
 * pose, and bounds learned switch angles against stale samples during fast folds. When motion
 * stops at an intermediate angle, a one-shot settle callback re-emits the current angle so
 * ikernel zeros hinge velocity. A foldable without the sensor is told the screen in use alone,
 * flat or shut.
 */
final class DuoHinge implements SensorEventListener {
    private static final String TAG = "iDroidHinge";
    private static final long SETTLE_MS = 180L;

    private final SensorManager manager;
    private final Sensor sensor;
    private final Runnable changed;
    private final Runnable settle;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final DuoHingeState state = new DuoHingeState();
    // On the main thread (the listener's and the activity's).
    private boolean listening;
    private float lastTold = -1f;
    private boolean loggedFirstRaw;

    /** Runs `changed` on the main thread as the angle moves, and `settle` once motion stops. */
    DuoHinge(Context c, Runnable changed, Runnable settle) {
        this.changed = changed;
        this.settle = settle;
        manager = c.getSystemService(SensorManager.class);
        sensor = manager != null && Build.VERSION.SDK_INT >= 30 ? manager.getDefaultSensor(Sensor.TYPE_HINGE_ANGLE) : null;
    }

    void start() {
        if (sensor == null || listening) return;
        listening = manager.registerListener(this, sensor, SensorManager.SENSOR_DELAY_GAME);
    }

    void stop() {
        if (!listening) return;
        manager.unregisterListener(this);
        handler.removeCallbacks(settle);
        listening = false;
        // What the hinge did meanwhile is not seen: neither its angle nor a move of the screen.
        state.reset();
        lastTold = -1f;
        loggedFirstRaw = false;
    }

    /**
     * The angle to tell iOS with the inner panel to show (`inner`: the unfolded screen in use)
     * or the outer one. Where Android moves to the other screen, the angle it does so at is kept.
     */
    float told(boolean inner) {
        float angle = state.told(inner);
        if (angle != lastTold) {
            Log.i(TAG, "raw=" + state.rawDegrees() + " inner=" + inner + " flat=" + state.isFlat()
                    + " -> told=" + angle);
            lastTold = angle;
            handler.removeCallbacks(settle);
            if (angle > 0f && angle < 180f) handler.postDelayed(settle, SETTLE_MS);
        }
        return angle;
    }

    @Override
    public void onSensorChanged(SensorEvent e) {
        if (e == null || e.values == null || e.values.length == 0) return;
        if (!state.onAngle(e.values[0])) return;
        if (!loggedFirstRaw) {
            loggedFirstRaw = true;
            Log.i(TAG, "first raw=" + state.rawDegrees());
        }
        changed.run();
    }

    @Override
    public void onAccuracyChanged(Sensor s, int accuracy) {}
}

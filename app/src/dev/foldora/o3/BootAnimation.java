// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Shader;
import android.graphics.drawable.Drawable;

/** Unfold once, then sweep the seam between the two colours on the right panel. */
final class BootAnimation {
    static final float INTRO = 1.2f, WIDTH = 56, TOP = -29, BOTTOM = 27;
    private static final float START = .48f, PERIOD = 1.6f, TAIL = 18;
    // M56,68 L82,49 in the launcher's 108-unit viewport, centred at (54,54).
    private static final float LENGTH = (float) Math.hypot(26, 19);
    private static final float ANGLE = (float) Math.toDegrees(Math.atan2(-19, 26));
    private final Drawable mark;
    private final Paint light = new Paint(Paint.ANTI_ALIAS_FLAG);

    BootAnimation(Context context) {
        mark = context.getDrawable(R.drawable.ic_launcher_foreground).mutate();
        mark.setBounds(-54, -54, 54, 54);
        light.setShader(new LinearGradient(0, 0, TAIL, 0,
                new int[]{0x0000ff73, 0xff00ed62, 0xff63ff96, 0xffe2ffcd, 0x0000ff73},
                new float[]{0, .53f, .81f, .91f, 1}, Shader.TileMode.CLAMP));
    }

    void draw(Canvas c, float cx, float cy, float unit, float t) {
        float x = Math.max(0, 1 - t / .7f);
        int save = c.save();
        c.translate(cx, cy);
        c.scale(unit * (1 - .85f * x * x * x), unit);
        mark.draw(c);
        if (t >= START) {
            float phase = (t - START) % PERIOD / PERIOD;
            // Keep the glow between the hinge and the outer edge.
            c.clipRect(2, -10, 28, 18);
            c.translate(2, 14);
            c.rotate(ANGLE);
            // Both ends of the cycle are off the panel, hiding the wrap.
            c.translate((LENGTH + TAIL + 6) * phase - TAIL - 3, 0);
            light.setAlpha(32);
            c.drawRect(0, -2.8f, TAIL, 2.8f, light);
            light.setAlpha(88);
            c.drawRect(0, -1.6f, TAIL, 1.6f, light);
            light.setAlpha(255);
            c.drawRect(0, -.82f, TAIL, .82f, light);
        }
        c.restoreToCount(save);
    }
}

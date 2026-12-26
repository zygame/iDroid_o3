// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.drawable.Drawable;

/** Unfold the same two panels used by the launcher around their central hinge. */
final class BootAnimation {
    static final float INTRO = 1.2f, WIDTH = 56, TOP = -29, BOTTOM = 27;
    private final Drawable mark;

    BootAnimation(Context context) {
        mark = context.getDrawable(R.drawable.ic_launcher_foreground).mutate();
        mark.setBounds(-54, -54, 54, 54);
    }

    void draw(Canvas c, float cx, float cy, float unit, float t) {
        float x = Math.max(0, 1 - t / .7f);
        int save = c.save();
        c.translate(cx, cy);
        c.scale(unit * (1 - .85f * x * x * x), unit);
        mark.draw(c);
        c.restoreToCount(save);
    }
}

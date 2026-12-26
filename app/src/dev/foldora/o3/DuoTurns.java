// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

/**
 * Which of an iPhone Duo's panels a foldable's screen shows, and which way its picture lies
 * there (DuoDisplay), apart from Android.
 *
 * Held upright and open like a book, a Duo is upright and its inner panel lies on its side, wide
 * (the device tree's display1 has display-rotation 270): iOS draws the inner panel's picture a
 * quarter turn from the device. An unfolded Android screen held the same way is at the rotation
 * its sizes say. Along the hinge it is as long as the folded screen is: where that is its height
 * (a Xiaomi MIX Fold 4's, 2224 x 2488 beside 1080 x 2520; a Pixel 10 Pro Fold's), it is held so
 * its own way up (rotation 0); where its width (a Xiaomi 18 Fold's, 1672 x 2364 beside
 * 1168 x 1712), a quarter turn from it (rotation 270, as that one turns to be held so).
 */
final class DuoTurns {
    /**
     * The panels' widths in inches (460 pixels an inch) and in points, the measures a screen's
     * shorter side is held against (unfoldedScreen).
     */
    private static final float OUTER_INCHES = 1398 / 460f, INNER_INCHES = 2007 / 460f;
    private static final int OUTER_POINTS = 466, INNER_POINTS = 669;

    private DuoTurns() {}

    // Android sensor angles run opposite to Display.getRotation(). Keep the
    // last stable quadrant near a diagonal, or when the phone lies flat.
    static int uprightTurns(int degrees, int previous) {
        if (degrees < 0) return previous;
        int nearest = ((degrees + 45) / 90) & 3;
        int distance = Math.abs(degrees - nearest * 90);
        return Math.min(distance, 360 - distance) <= 32 ? (-nearest & 3) : previous;
    }

    static int overlayTurns(boolean fixed, int display, int physical) {
        return fixed ? (display - physical) & 3 : 0;
    }

    /**
     * Whether a screen is a foldable's unfolded one, to show the inner panel: its shorter side
     * (`shorterPixels`) nearer to the inner panel's width than to the outer's. In inches, at its
     * pixels an inch (`dpi`); where those are not known (0 or less), in points at the device's
     * own density (`stableDensity`, DENSITY_DEVICE_STABLE). Neither moves with Android's display
     * size, which lays the screen out at another density (a Xiaomi 18 Fold's unfolded screen,
     * 1672 pixels across, is 608 points at its own 440 dpi and 557 at 480).
     */
    static boolean unfoldedScreen(int shorterPixels, float dpi, int stableDensity) {
        if (dpi > 0f) return shorterPixels / dpi * 2 > OUTER_INCHES + INNER_INCHES;
        if (stableDensity <= 0) return false;
        return shorterPixels * 160f / stableDensity * 2 > OUTER_POINTS + INNER_POINTS;
    }

    /**
     * The unfolded screen's quarter turns held open like a book, as PanelView counts them (from
     * portrait: a screen whose own way up is landscape is a quarter turn at Surface.ROTATION_0),
     * from its sides its own way up and the folded screen's longer side (any one length unit).
     * Where the folded screen's is not known yet (0 or less), its shape says: a landscape screen
     * (a Pixel Fold's, a Galaxy Z Fold 8's) or a near-square portrait one (a MIX Fold 4's, a
     * Pixel 10 Pro Fold's) is held its own way up, a tall portrait one (a Xiaomi 18 Fold's, 1.41)
     * a quarter turn from it.
     */
    static int bookTurns(float unfoldedWidth, float unfoldedHeight, float foldedLong) {
        if (!(unfoldedWidth > 0f) || !(unfoldedHeight > 0f)) return 3;
        int rotation;
        if (foldedLong > 0f)
            rotation = Math.abs(unfoldedHeight - foldedLong) <= Math.abs(unfoldedWidth - foldedLong) ? 0 : 3;
        else
            rotation = unfoldedHeight >= 1.25f * unfoldedWidth ? 3 : 0;
        return unfoldedWidth > unfoldedHeight ? (rotation + 1) & 3 : rotation;
    }

    /**
     * The quarter turns the panel's picture is shown at on the screen (as PanelView takes them),
     * for the screen's own (`screenTurns`): those, but for the inner panel on the unfolded screen
     * (`unfoldedScreen`), whose picture lies a quarter turn from the book-held device
     * (`bookTurns`). iOS is told the device's turns from these (PanelLink): the picture's, and a
     * quarter turn more for the inner panel's.
     */
    static int pictureTurns(int screenTurns, boolean unfoldedScreen, int bookTurns) {
        return pictureTurns(screenTurns, unfoldedScreen, bookTurns, false);
    }

    /**
     * As {@link #pictureTurns(int, boolean, int)}, with orientation lock (`portraitLocked`):
     * locked upright means `deviceTurns == 0`, which is picture turn 0 on the folded outer panel
     * and picture turn 3 (upright like a book) on the unfolded inner panel.
     */
    static int pictureTurns(int screenTurns, boolean unfoldedScreen, int bookTurns, boolean portraitLocked) {
        if (portraitLocked) return unfoldedScreen ? 3 : 0;
        if (!unfoldedScreen) return screenTurns & 3;
        return (screenTurns - bookTurns - 1) & 3;
    }

    /**
     * Whether a Duo host window's fixed landscape orientation should prefer reverse landscape
     * (`ROTATION_270` on Xiaomi 18 Fold where book-open `bookTurns == 3`) so the unfolded inner
     * panel aligns upright without a 180-degree flip.
     */
    static boolean prefersReverseLandscape(int bookTurns) {
        return (bookTurns & 3) == 3;
    }

    /**
     * The guest device's quarter turns for the physical screen orientation (`physicalScreenTurns`),
     * matching `unfoldedScreen ? (pictureTurns(physicalScreenTurns, true, bookTurns) + 1) & 3 :
     * physicalScreenTurns & 3`.
     */
    static int deviceTurnsForPhysical(int physicalScreenTurns, boolean unfoldedScreen, int bookTurns) {
        if (!unfoldedScreen) return physicalScreenTurns & 3;
        return (physicalScreenTurns - bookTurns) & 3;
    }
}

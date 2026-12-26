// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

public final class DuoTurnsTest {
    public static void main(String[] args) {
        for (int display = 0; display < 4; ++display) {
            for (int physical = 0; physical < 4; ++physical) {
                int q = DuoTurns.uprightTurns((360 - physical * 90) % 360, 0);
                if (q != physical || DuoTurns.overlayTurns(true, display, q) != ((display - physical) & 3)
                        || DuoTurns.overlayTurns(false, display, q) != 0) throw new AssertionError("overlay");
            }
        }
        if (DuoTurns.uprightTurns(-1, 3) != 3 || DuoTurns.uprightTurns(45, 1) != 1
                || DuoTurns.uprightTurns(359, 2) != 0) throw new AssertionError("sensor hysteresis");
        // Unfolded and folded screens: shorter side in pixels, pixels an inch (the panel's own,
        // as Android reports xdpi), the device's own density.
        if (!DuoTurns.unfoldedScreen(1672, 381.9f, 440)) throw new AssertionError("Xiaomi 18 Fold, unfolded");
        if (DuoTurns.unfoldedScreen(1168, 385.3f, 440)) throw new AssertionError("Xiaomi 18 Fold, folded");
        if (!DuoTurns.unfoldedScreen(2224, 418f, 480)) throw new AssertionError("MIX Fold 4, unfolded");
        if (DuoTurns.unfoldedScreen(1080, 418f, 480)) throw new AssertionError("MIX Fold 4, folded");
        if (!DuoTurns.unfoldedScreen(2076, 373f, 420)) throw new AssertionError("Pixel 10 Pro Fold, unfolded");
        if (DuoTurns.unfoldedScreen(1080, 422f, 420)) throw new AssertionError("Pixel 10 Pro Fold, folded");
        if (!DuoTurns.unfoldedScreen(1848, 404.2f, 420)) throw new AssertionError("Galaxy Z Fold 8, unfolded");
        if (DuoTurns.unfoldedScreen(1248, 428.2f, 420)) throw new AssertionError("Galaxy Z Fold 8, folded");
        // Without pixels an inch, the device's own density. The density Android's display size
        // sets is no input: at a logical 480 dpi the Xiaomi 18 Fold's unfolded screen would be
        // 557 points, under the 567.5 between the panels, and taken for the folded one.
        if (!DuoTurns.unfoldedScreen(1672, 0f, 440)) throw new AssertionError("Xiaomi 18 Fold, unfolded, no dpi");
        if (DuoTurns.unfoldedScreen(1168, 0f, 440)) throw new AssertionError("Xiaomi 18 Fold, folded, no dpi");
        if (!DuoTurns.unfoldedScreen(1848, 0f, 420)) throw new AssertionError("Galaxy Z Fold 8, unfolded, no dpi");
        if (DuoTurns.unfoldedScreen(1248, 0f, 420)) throw new AssertionError("Galaxy Z Fold 8, folded, no dpi");
        if (DuoTurns.unfoldedScreen(1672, 0f, 0)) throw new AssertionError("nothing known");

        // The unfolded screen's sides its own way up and the folded screen's longer side, in
        // inches (pixels over pixels an inch).
        int xiaomi18 = DuoTurns.bookTurns(1672 / 440f, 2364 / 440f, 1712 / 440f);  // Xiaomi 18 Fold
        int mixFold4 = DuoTurns.bookTurns(2224 / 418f, 2488 / 418f, 2520 / 418f);  // Xiaomi MIX Fold 4
        int pixel10 = DuoTurns.bookTurns(2076 / 390f, 2152 / 390f, 2364 / 390f);   // Pixel 10 Pro Fold
        // The 2023 Pixel Fold and Galaxy Z Fold 8: their unfolded screens' own way up is
        // landscape (PanelView counts that as a quarter turn), and they are held so.
        int pixelFold = DuoTurns.bookTurns(2208 / 380f, 1840 / 380f, 2092 / 408f);
        int zFold8 = DuoTurns.bookTurns(2448 / 404.2f, 1848 / 404.2f, 1972 / 428.2f);
        if (xiaomi18 != 3) throw new AssertionError("Xiaomi 18 Fold: " + xiaomi18);
        if (mixFold4 != 0) throw new AssertionError("MIX Fold 4: " + mixFold4);
        if (pixel10 != 0) throw new AssertionError("Pixel 10 Pro Fold: " + pixel10);
        if (pixelFold != 1) throw new AssertionError("Pixel Fold: " + pixelFold);
        if (zFold8 != 1) throw new AssertionError("Galaxy Z Fold 8: " + zFold8);

        // The folded screen not seen yet: the unfolded one's shape says the same.
        if (DuoTurns.bookTurns(1672, 2364, 0) != xiaomi18) throw new AssertionError("Xiaomi 18, unseen");
        if (DuoTurns.bookTurns(2224, 2488, 0) != mixFold4) throw new AssertionError("MIX Fold 4, unseen");
        if (DuoTurns.bookTurns(2076, 2152, 0) != pixel10) throw new AssertionError("Pixel 10 Pro, unseen");
        if (DuoTurns.bookTurns(2208, 1840, 0) != pixelFold) throw new AssertionError("Pixel Fold, unseen");
        if (DuoTurns.bookTurns(2448, 1848, 0) != zFold8) throw new AssertionError("Galaxy Z Fold 8, unseen");

        for (int q = 0; q < 4; q++) {
            // The outer panel on the folded screen: the screen's own turns.
            if (DuoTurns.pictureTurns(q, false, 0) != q) throw new AssertionError("folded " + q);
            // The Xiaomi 18 Fold's, unfolded: the screen's own, as before.
            if (DuoTurns.pictureTurns(q, true, xiaomi18) != q) throw new AssertionError("Xiaomi 18 " + q);
            // Orientation lock keeps deviceTurns == 0: picture turn 0 folded, 3 unfolded.
            if (DuoTurns.pictureTurns(q, false, zFold8, true) != 0) throw new AssertionError("locked folded " + q);
            if (DuoTurns.pictureTurns(q, true, zFold8, true) != 3) throw new AssertionError("locked unfolded " + q);
            if (DuoTurns.pictureTurns(q, false, xiaomi18, true) != 0) throw new AssertionError("Xiaomi 18 locked folded " + q);
            if (DuoTurns.pictureTurns(q, true, xiaomi18, true) != 3) throw new AssertionError("Xiaomi 18 locked unfolded " + q);
        }
        // Held like a book, iOS is told an upright device: the picture's turns and one more for
        // the inner panel (PanelLink, DuoDisplay.deviceTurns).
        for (int book : new int[]{xiaomi18, mixFold4, pixel10, pixelFold, zFold8})
            if (((DuoTurns.pictureTurns(book, true, book) + 1) & 3) != 0)
                throw new AssertionError("book " + book);
        // The MIX Fold 4 held like a book, its own way up: the picture a quarter turn.
        if (DuoTurns.pictureTurns(0, true, mixFold4) != 3) throw new AssertionError("MIX Fold 4 book");
        // Turned a quarter from that (rotation 1): the device on its side, the picture upright.
        if (DuoTurns.pictureTurns(1, true, mixFold4) != 0) throw new AssertionError("MIX Fold 4 turned");

        // Fixed landscape preference: reverse landscape for bookTurns==3 (Xiaomi 18 Fold), normal otherwise.
        if (!DuoTurns.prefersReverseLandscape(xiaomi18)) throw new AssertionError("Xiaomi 18 reverse landscape");
        for (int book : new int[]{mixFold4, pixel10, pixelFold, zFold8}) {
            if (DuoTurns.prefersReverseLandscape(book))
                throw new AssertionError("unexpected reverse landscape for book=" + book);
        }

        // Physical screen turns -> guest device turns match pictureTurns + 1 (unfolded) or identity (folded).
        for (int book : new int[]{xiaomi18, mixFold4, pixel10, pixelFold, zFold8}) {
            for (int s = 0; s < 4; s++) {
                if (DuoTurns.deviceTurnsForPhysical(s, false, book) != (s & 3))
                    throw new AssertionError("folded deviceTurns book=" + book + " s=" + s);
                int expected = (DuoTurns.pictureTurns(s, true, book) + 1) & 3;
                if (DuoTurns.deviceTurnsForPhysical(s, true, book) != expected)
                    throw new AssertionError("unfolded deviceTurns book=" + book + " s=" + s);
            }
        }
        if (DuoTurns.deviceTurnsForPhysical(3, true, xiaomi18) != 0)
            throw new AssertionError("Xiaomi 18 unfolded book-open");
        if (DuoTurns.deviceTurnsForPhysical(2, true, xiaomi18) != 3)
            throw new AssertionError("Xiaomi 18 unfolded 90deg CW");
    }
}

// SPDX-License-Identifier: GPL-3.0-or-later
package dev.foldora.o3;

class Kernel {
    static java.io.File home(android.content.Context c) { return Device.current(c).home(c); }
}

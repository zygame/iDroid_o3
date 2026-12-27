// SPDX-License-Identifier: GPL-3.0-or-later

package dev.foldora.o3;

import android.content.Context;
import java.io.File;

enum Device {
    PHONE;
    File home(Context c) { return c.getCacheDir(); }
}

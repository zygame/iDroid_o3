// SPDX-License-Identifier: GPL-3.0-or-later

package dev.foldora.o3;

import java.io.File;
import java.nio.file.Files;
import java.util.Arrays;
import org.json.JSONObject;

/** Run on Android with a writable scratch directory as the first argument. */
public final class CameraProfileTest {
    public static void main(String[] args) throws Exception {
        File root = Files.createTempDirectory(new File(args[0]).toPath(), "camera").toFile();
        File provider = new File(root, "System/Library/MediaCapture/ISP.mediacapture");
        File inventory = new File(root, "inventory.json");
        File tool = new File(root, "fwprep");
        try {
            JSONObject lenses = new JSONObject().put("Front Camera", new JSONObject().put("width", 1280)
                    .put("height", 720));
            GuestFiles.CameraCommand fresh = GuestFiles.cameraCommand(tool, root, provider, inventory, lenses, true);
            ProcessBuilder on = fresh.builder;
            if (on == null || fresh.staleInventory || !on.command().contains("-microphone"))
                throw new AssertionError("missing input");
            if (fresh.enableDuoPreview(false, 2) || fresh.enableDuoPreview(true, 1)
                    || on.environment().containsKey("IDROID_CAMERA_DEVICE"))
                throw new AssertionError("opted in without a complete Duo setup");
            if (!fresh.enableDuoPreview(true, 2) || !"lhasa".equals(on.environment().get("IDROID_CAMERA_DEVICE")))
                throw new AssertionError("missing Duo profile request");
            byte[] saved = Files.readAllBytes(inventory.toPath());
            if (GuestFiles.cameraCommand(tool, root, provider, inventory, null, false).builder != null)
                throw new AssertionError("installed a camera from stale inventory on first boot");
            if (!provider.getParentFile().mkdirs() || !provider.createNewFile()) throw new AssertionError();
            for (JSONObject failed : new JSONObject[]{null, new JSONObject()}) {
                GuestFiles.CameraCommand fallback = GuestFiles.cameraCommand(tool, root, provider, inventory, failed, false);
                ProcessBuilder off = fallback.builder;
                // The microphone flag is the last argument; a taskset prefix in front of it (an
                // M5 device, tiann/iDroid#1961) must not change what the two commands share.
                java.util.List<String> onCommand = on.command();
                if (!fallback.staleInventory || off == null || fallback.enableDuoPreview(true, 2)
                        || off.environment().containsKey("IDROID_CAMERA_DEVICE")
                        || !off.command().equals(onCommand.subList(0, onCommand.size() - 1))
                        || !Arrays.equals(saved, Files.readAllBytes(inventory.toPath())))
                    throw new AssertionError("lost cached lenses or retained input");
            }
        } finally {
            inventory.delete();
            provider.delete();
            for (File dir = provider.getParentFile(); !dir.equals(root); dir = dir.getParentFile()) dir.delete();
            root.delete();
        }
    }
}

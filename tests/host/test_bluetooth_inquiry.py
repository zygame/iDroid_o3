# SPDX-License-Identifier: GPL-3.0-or-later
"""Replay Android broadcasts and the 24B156 inquiry deadline without a radio."""

from pathlib import Path
import subprocess
import tempfile
import unittest


PANEL = Path(__file__).resolve().parents[2] / "app/src/dev/idroid/panel"

STUBS = {
    "android.Manifest": 'public static class permission { public static final String BLUETOOTH_PRIVILEGED = ""; }',
    "android.os.Build": "public static class VERSION { public static int SDK_INT = 37; }",
    "android.os.SystemClock": "public static long now; public static long elapsedRealtime() { return now; }",
    "android.content.Context": """
        public static final int RECEIVER_EXPORTED = 1;
        public static BroadcastReceiver listener;
        public <T> T getSystemService(Class<T> type) {
            if (type == android.media.AudioManager.class) return type.cast(new android.media.AudioManager());
            return type.cast(new android.bluetooth.BluetoothManager());
        }
        public void registerReceiver(BroadcastReceiver r, IntentFilter f, String p, Object h, int flags) { listener=r; }
        public void unregisterReceiver(BroadcastReceiver r) { listener=null; }
    """,
    "android.util.Log": """
        public static String last, skipped;
        public static int i(String tag, String msg) {
            last = msg;
            if (msg.startsWith("Classic discovery skipped:")) skipped = msg;
            return 0;
        }
        public static int w(String tag, String msg) { last = msg; return 0; }
    """,
    "android.media.AudioDeviceInfo": """
        public static final int TYPE_BLUETOOTH_SCO = 7, TYPE_BLE_HEADSET = 26, TYPE_BLE_SPEAKER = 27;
        private final int type;
        public AudioDeviceInfo(int type) { this.type = type; }
        public int getType() { return type; }
    """,
    "android.media.AudioManager": """
        public static final int MODE_NORMAL = 0, MODE_IN_CALL = 2, GET_DEVICES_OUTPUTS = 2;
        public static boolean musicActive, scoOn;
        public static int mode = MODE_NORMAL;
        public static AudioDeviceInfo commDevice;
        public static AudioDeviceInfo[] outputs = new AudioDeviceInfo[0];
        public boolean isMusicActive() { return musicActive; }
        public int getMode() { return mode; }
        public boolean isBluetoothScoOn() { return scoOn; }
        public AudioDeviceInfo getCommunicationDevice() { return commDevice; }
        public AudioDeviceInfo[] getDevices(int flags) { return outputs; }
    """,
    "android.content.BroadcastReceiver": "public void onReceive(Context c, Intent i) {}",
    "android.content.Intent": """
        private final String action;
        private final java.util.Map<String, Object> extras = new java.util.HashMap<>();
        public Intent(String action) { this.action = action; }
        public String getAction() { return action; }
        public Intent putExtra(String name, Object value) { extras.put(name, value); return this; }
        public boolean hasExtra(String name) { return extras.containsKey(name); }
        @SuppressWarnings("unchecked")
        public <T> T getParcelableExtra(String name) { return (T) extras.get(name); }
        public String getStringExtra(String name) { return (String) extras.get(name); }
        public int getIntExtra(String name, int fallback) {
            return extras.get(name) instanceof Integer ? (Integer) extras.get(name) : fallback;
        }
        public short getShortExtra(String name, short fallback) {
            return extras.get(name) instanceof Short ? (Short) extras.get(name) : fallback;
        }
    """,
    "android.content.IntentFilter": "public IntentFilter(String action) {} public void addAction(String action) {}",
    "android.bluetooth.BluetoothManager": """
        public static boolean gattConnected;
        public java.util.List<BluetoothDevice> getConnectedDevices(int p) {
            return gattConnected && p == BluetoothProfile.GATT
                    ? java.util.Collections.singletonList(new BluetoothDevice())
                    : java.util.Collections.emptyList();
        }
    """,
    "android.bluetooth.BluetoothProfile": """
        public static final int A2DP=2, HEADSET=1, GATT=7, GATT_SERVER=8,
            STATE_DISCONNECTED=0, STATE_CONNECTING=1, STATE_CONNECTED=2, STATE_DISCONNECTING=3;
    """,
    "android.bluetooth.BluetoothAdapter": """
        public static final String ACTION_CONNECTION_STATE_CHANGED="changed", ACTION_DISCOVERY_FINISHED="finished",
            ACTION_STATE_CHANGED="state", EXTRA_CONNECTION_STATE="conn_state";
        public static final int STATE_CONNECTING=1, STATE_CONNECTED=2;
        public static int connected, connectedState = 2;
        public static boolean bondedConnected;
        public static long started, cancelled;
        public boolean isEnabled() { return true; }
        public int getProfileConnectionState(int profile) { return profile == connected ? connectedState : 0; }
        public java.util.Set<BluetoothDevice> getBondedDevices() {
            return bondedConnected
                    ? java.util.Collections.singleton(new BluetoothDevice())
                    : java.util.Collections.emptySet();
        }
        public boolean isDiscovering() { return false; }
        public boolean startDiscovery() { started = android.os.SystemClock.now; return true; }
        public void cancelDiscovery() { cancelled = android.os.SystemClock.now; }
    """,
    "android.bluetooth.BluetoothDevice": """
        public static final int TRANSPORT_AUTO=0, TRANSPORT_BREDR=1, TRANSPORT_LE=2, DEVICE_TYPE_UNKNOWN=0, DEVICE_TYPE_CLASSIC=1,
            DEVICE_TYPE_LE=2, DEVICE_TYPE_DUAL=3;
        public static final String ACTION_FOUND="found", ACTION_NAME_CHANGED="name", ACTION_CLASS_CHANGED="class",
            ACTION_ACL_CONNECTED="acl", EXTRA_DEVICE="device", EXTRA_DISCOVERY_RESULT_TYPE="type", EXTRA_RSSI="rssi",
            EXTRA_NAME="name", EXTRA_CLASS="class", EXTRA_TRANSPORT="transport";
        private final String address;
        public BluetoothDevice() { this("01:02:03:04:05:06"); }
        public BluetoothDevice(String address) { this.address = address; }
        public boolean equals(Object o) {
            return o instanceof BluetoothDevice && address.equals(((BluetoothDevice)o).address);
        }
        public int hashCode() { return address.hashCode(); }
        public boolean isConnected(int transport) { return BluetoothAdapter.bondedConnected; }
        public BluetoothClass cls = new BluetoothClass();
        public String name = "test";
        public BluetoothClass getBluetoothClass() { return cls; }
        public String getName() { return name; }
        public String getAddress() { return address; }
        public int deviceType = DEVICE_TYPE_CLASSIC;
        public BluetoothDevice(int type) { this(); deviceType = type; }
        public int getType() { return deviceType; }
    """,
    "android.bluetooth.BluetoothClass": """
        public static class Device { public static class Major { public static final int AUDIO_VIDEO=1024; } }
        private final int cod;
        public BluetoothClass() { this(0x240418); }
        public BluetoothClass(int value) { cod = value; }
        public int getMajorDeviceClass() { return cod & 0x1f00; }
        public int getDeviceClass() { return cod & 0x1ffc; }
        public boolean hasService(int bit) { return (cod & bit) != 0; }
    """,
    "android.net.MacAddress": """
        public static MacAddress fromString(String value) { return new MacAddress(); }
        public byte[] toByteArray() { return new byte[]{1,2,3,4,5,6}; }
    """,
    "android.system.ErrnoException": "",
    "android.system.StructPollfd": "public java.io.FileDescriptor fd = new java.io.FileDescriptor();",
    "android.system.OsConstants": "public static final int SHUT_RDWR=2;",
    "android.system.Os": """
        public static boolean shortWrite, acl, ended;
        public static long written;
        public static android.content.Intent connection;
        public static final java.util.List<byte[]> packets = new java.util.ArrayList<>();
        public static final java.util.List<android.content.Intent> broadcasts = new java.util.ArrayList<>();
        public static int poll(StructPollfd[] fds, int timeout) throws ErrnoException {
            android.os.SystemClock.now += timeout;
            if (timeout > 0) {
                for (android.content.Intent i : broadcasts) android.content.Context.listener.onReceive(null, i);
                broadcasts.clear();
            }
            if (acl && android.os.SystemClock.now >= 2000) {
                acl = false;
                android.content.Context.listener.onReceive(null, connection);
            }
            return ended || android.os.SystemClock.now >= deadline ? 1 : 0;
        }
        public static long deadline = 5120;
        public static void shutdown(java.io.FileDescriptor fd, int how) throws ErrnoException { ended=true; }
        public static int write(java.io.FileDescriptor fd, byte[] b, int offset, int size)
                throws java.io.IOException, ErrnoException {
            written = android.os.SystemClock.now;
            if (!shortWrite) packets.add(java.util.Arrays.copyOfRange(b, offset, offset + size));
            return shortWrite ? size-1 : size;
        }
    """,
    "dev.idroid.panel.Kernel": """
        static boolean carPlay = true;
        static boolean carPlayBluetooth() { return carPlay; }
    """,
    "dev.idroid.panel.BluetoothLink": """
        static android.bluetooth.BluetoothAdapter adapter(android.content.Context c) {
            return new android.bluetooth.BluetoothAdapter();
        }
    """,
    "dev.idroid.panel.BluetoothOutput": """
        static boolean hasActive = true;
        static int activeCallsLeft = -1;
        static android.bluetooth.BluetoothDevice active(android.content.Context c, android.bluetooth.BluetoothAdapter a) {
            if (activeCallsLeft >= 0) {
                if (activeCallsLeft == 0) return null;
                --activeCallsLeft;
            }
            return hasActive ? new android.bluetooth.BluetoothDevice() : null;
        }
    """,
    "dev.idroid.panel.BluetoothCarPlay": """
        static class Candidate {
            byte[] record = new byte[14];
            boolean sent;
            void reported() { sent=true; }
        }
    """,
    "dev.idroid.panel.BluetoothPairing": """
        BluetoothDiscovery.AudioPeers<android.bluetooth.BluetoothDevice> audio = new BluetoothDiscovery.AudioPeers<>();
        BluetoothCarPlay.Candidate candidate;
        BluetoothCarPlay.Candidate carCandidate() { return android.os.SystemClock.now >= 3100 ? candidate : null; }
    """,
}

DRIVER = """package dev.idroid.panel;
import android.bluetooth.*;
import static android.bluetooth.BluetoothDevice.*;
import android.content.Context;
import android.content.Intent;
import android.media.AudioDeviceInfo;
import android.media.AudioManager;
import android.os.SystemClock;
import android.system.*;
import android.util.Log;

public class InquiryReplay {
    private static void check(boolean ok) { if (!ok) throw new AssertionError(); }
    private static void results(BluetoothDevice device, Integer expectedRssi, Intent... events) throws Exception {
        SystemClock.now = 350;
        BluetoothAdapter.connected = 0;
        Os.shortWrite = Os.ended = Os.acl = false;
        Os.packets.clear();
        java.util.Collections.addAll(Os.broadcasts, events);
        BluetoothPairing pairing = new BluetoothPairing();
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()}, new BluetoothDiscovery(), pairing, 0);
        check(Context.listener == null && Os.broadcasts.isEmpty());
        check(Os.packets.size() == (expectedRssi == null ? 0 : 1));
        if (expectedRssi != null) {
            byte[] packet = Os.packets.get(0);
            check(packet[6] == 0x18 && packet[7] == 0x04 && packet[8] == 0x24);
            check(packet[9] == expectedRssi);
            check("Headset".equals(new String(packet, 10, packet.length - 10, java.nio.charset.StandardCharsets.UTF_8)));
        }
        byte[] request = {'C',1,2,3,4,5,6};
        check(pairing.audio.take(request, SystemClock.now) == null);
        pairing.audio.input(SystemClock.now + 1);
        BluetoothDevice selected = pairing.audio.take(request, SystemClock.now + 2);
        check(expectedRssi == null ? selected == null : device.equals(selected));
    }
    private static void sightings() throws Exception {
        BluetoothDevice device = new BluetoothDevice();
        device.name = null;
        device.cls = null;
        Intent found = new Intent(ACTION_FOUND).putExtra(EXTRA_DEVICE, device)
                .putExtra(EXTRA_CLASS, new BluetoothClass()).putExtra(EXTRA_NAME, "Headset");
        // Android can deliver a different BluetoothDevice object for the same address.
        BluetoothDevice update = new BluetoothDevice(device.getAddress());
        update.cls = null;
        Intent named = new Intent(ACTION_NAME_CHANGED).putExtra(EXTRA_DEVICE, update).putExtra(EXTRA_NAME, "Headset");
        results(device, 0, found, found, named); // optional RSSI, repeated sightings
        check("Classic discovery: found=2 classic=2 missingRssi=2 forwarded=1".equals(android.util.Log.last));
        results(device, null, named); // a late name alone cannot create a sighting in another scan
        Intent measured = new Intent(ACTION_FOUND).putExtra(EXTRA_DEVICE, device)
                .putExtra(EXTRA_CLASS, new BluetoothClass()).putExtra(EXTRA_RSSI, (short)-74);
        results(device, -74, measured, named); // no class in the name update or the getter
        update.cls = new BluetoothClass(0);
        results(device, -74, measured, named); // an empty getter must not replace the broadcast class
        Intent unresolved = new Intent(ACTION_FOUND).putExtra(EXTRA_DEVICE, device)
                .putExtra(EXTRA_CLASS, new BluetoothClass(0)).putExtra(EXTRA_RSSI, (short)-66);
        update.cls = new BluetoothClass();
        results(device, -66, unresolved, named); // a later getter can resolve an initially empty class
        update.cls = null;
        results(device, -66, measured, unresolved, named); // a zero broadcast must not erase a known class
        results(device, -74, measured, found); // missing RSSI must not erase a measurement
        results(device, -57, found.putExtra(EXTRA_RSSI, (short)-57));
        results(device, null, found.putExtra(EXTRA_RSSI, (short)127), named);
        results(device, null, found.putExtra(EXTRA_RSSI, (short)-128), named);
        results(device, null, found.putExtra(EXTRA_RSSI, "bad"), named);
        Intent unnamed = new Intent(ACTION_FOUND).putExtra(EXTRA_DEVICE, device)
                .putExtra(EXTRA_CLASS, new BluetoothClass());
        results(device, 0, unnamed, named);
        results(device, null, unnamed, new Intent(ACTION_NAME_CHANGED)
                .putExtra(EXTRA_DEVICE, new BluetoothDevice("01:02:03:04:05:07")).putExtra(EXTRA_NAME, "Headset"));
        results(device, -61, unnamed, found.putExtra(EXTRA_RSSI, (short)-61));
        results(device, null, unnamed.putExtra(EXTRA_DISCOVERY_RESULT_TYPE, DEVICE_TYPE_LE), named);
    }
    private static void resetAudio() {
        AudioManager.musicActive = AudioManager.scoOn = false;
        AudioManager.mode = AudioManager.MODE_NORMAL;
        AudioManager.commDevice = null;
        AudioManager.outputs = new AudioDeviceInfo[0];
        BluetoothManager.gattConnected = false;
        BluetoothAdapter.bondedConnected = false;
        BluetoothAdapter.connectedState = BluetoothProfile.STATE_CONNECTED;
        BluetoothOutput.hasActive = true;
        BluetoothOutput.activeCallsLeft = -1;
        Kernel.carPlay = true;
        Os.connection = new Intent(ACTION_ACL_CONNECTED).putExtra(EXTRA_TRANSPORT, TRANSPORT_BREDR);
        Os.deadline = 5120;
        Log.last = Log.skipped = null;
    }
    private static void scan(int profile, boolean car, boolean shortWrite, boolean expectStart) throws Exception {
        SystemClock.now = 350; // BluetoothLink's debounce
        BluetoothAdapter.connected = profile;
        BluetoothAdapter.started = BluetoothAdapter.cancelled = Os.written = -1;
        Os.shortWrite = shortWrite;
        Os.ended = false;
        Os.acl = car && profile == 0;
        BluetoothPairing pairing = new BluetoothPairing();
        if (car) pairing.candidate = new BluetoothCarPlay.Candidate();
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()}, new BluetoothDiscovery(), pairing, 0);
        check(Context.listener == null);
        check(BluetoothAdapter.started == (expectStart ? 350 : -1));
        if (car) {
            check(Os.written >= 3100 && Os.written < 5120);
            check(pairing.candidate.sent != shortWrite);
            if (profile == 0) check(BluetoothAdapter.cancelled < 3100);
        } else if (android.os.Build.VERSION.SDK_INT >= 37 && profile == BluetoothProfile.A2DP
                && BluetoothOutput.hasActive) {
            check(Os.written == 350 + 1280);
        } else if (expectStart) {
            check(Os.written == -1 && BluetoothAdapter.cancelled >= 5120);
        }
    }
    public static void main(String[] args) throws Exception {
        resetAudio();
        android.os.Build.VERSION.SDK_INT = 31;
        sightings();
        android.os.Build.VERSION.SDK_INT = 36;
        sightings();
        android.os.Build.VERSION.SDK_INT = 37;
        // Baseline idle and API 37 A2DP active-route handoff
        resetAudio();
        scan(0, false, false, true);
        scan(BluetoothProfile.A2DP, false, false, false);

        // Standby smartwatch (GATT + standby HFP + bonded ACL) on API 37:
        // discovery must run (not skipped) and cap radio time to COEXIST_SCAN_MS (6 s).
        resetAudio();
        BluetoothManager.gattConnected = true;
        BluetoothAdapter.bondedConnected = true;
        Os.deadline = 10_000;
        scan(BluetoothProfile.HEADSET, false, false, true);
        check(BluetoothAdapter.cancelled == 6000 || BluetoothAdapter.cancelled == 6350);
        check(Log.skipped == null);

        // Active HFP voice call blocks discovery and logs a privacy-safe category.
        resetAudio();
        AudioManager.mode = AudioManager.MODE_IN_CALL;
        scan(BluetoothProfile.HEADSET, false, false, false);
        check("Classic discovery skipped: bt_voice".equals(Log.skipped));

        // Active Bluetooth SCO communication device blocks discovery even in MODE_NORMAL.
        resetAudio();
        AudioManager.commDevice = new AudioDeviceInfo(AudioDeviceInfo.TYPE_BLUETOOTH_SCO);
        scan(BluetoothProfile.HEADSET, false, false, false);
        check("Classic discovery skipped: bt_voice".equals(Log.skipped));

        // Active LE Audio call (TYPE_BLE_HEADSET) with NO Classic profiles connected must block discovery.
        resetAudio();
        BluetoothManager.gattConnected = true;
        AudioManager.commDevice = new AudioDeviceInfo(AudioDeviceInfo.TYPE_BLE_HEADSET);
        scan(0, false, false, false);
        check("Classic discovery skipped: bt_voice".equals(Log.skipped));

        // Active LE Audio media playback with NO Classic profiles connected must block discovery.
        resetAudio();
        BluetoothManager.gattConnected = true;
        AudioManager.musicActive = true;
        AudioManager.outputs = new AudioDeviceInfo[]{new AudioDeviceInfo(AudioDeviceInfo.TYPE_BLE_HEADSET)};
        scan(0, false, false, false);
        check("Classic discovery skipped: le_audio_playing".equals(Log.skipped));

        // API 37 with connected A2DP but NO usable routed output (active() == null) and idle media
        // must fall through to bounded Classic discovery instead of returning empty.
        resetAudio();
        BluetoothOutput.hasActive = false;
        Os.deadline = 10_000;
        scan(BluetoothProfile.A2DP, false, false, true);
        check(BluetoothAdapter.cancelled == 6000);
        check(Log.skipped == null);

        // API 37 with connected A2DP whose route disappears during the 1.28 s handoff delay
        // must fall through to Classic discovery instead of returning empty.
        resetAudio();
        BluetoothOutput.activeCallsLeft = 1;
        Os.deadline = 10_000;
        SystemClock.now = 350;
        BluetoothAdapter.connected = BluetoothProfile.A2DP;
        BluetoothAdapter.started = BluetoothAdapter.cancelled = Os.written = -1;
        Os.ended = false;
        Os.acl = false;
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()},
                new BluetoothDiscovery(), new BluetoothPairing(), 0);
        check(Os.written == -1);
        check(BluetoothAdapter.started == 350 + 1280);
        check(BluetoothAdapter.cancelled == 6000);
        check(Log.skipped == null);

        // Non-CarPlay direct poll path with standby link caps at COEXIST_SCAN_MS (6 s).
        resetAudio();
        Kernel.carPlay = false;
        BluetoothManager.gattConnected = true;
        Os.deadline = 10_000;
        SystemClock.now = 350;
        BluetoothAdapter.connected = 0;
        BluetoothAdapter.started = BluetoothAdapter.cancelled = -1;
        Os.ended = false;
        Os.acl = false;
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()},
                new BluetoothDiscovery(), new BluetoothPairing(), 0);
        check(BluetoothAdapter.started == 350);
        check(BluetoothAdapter.cancelled == 6350);

        // API 36 CarPlay + standby vs active A2DP/HFP
        android.os.Build.VERSION.SDK_INT = 36;
        resetAudio();
        scan(0, true, false, true);
        // Active HFP call with CarPlay accessory still delivers accessory without radio scan
        resetAudio();
        AudioManager.mode = AudioManager.MODE_IN_CALL;
        scan(BluetoothProfile.HEADSET, true, false, false);
        scan(BluetoothProfile.HEADSET, true, true, false);
        // Standby A2DP (not playing) allows discovery; playing A2DP skips and logs reason
        resetAudio();
        scan(BluetoothProfile.A2DP, false, false, true);
        resetAudio();
        AudioManager.musicActive = true;
        scan(BluetoothProfile.A2DP, false, false, false);
        check("Classic discovery skipped: a2dp_playing".equals(Log.skipped));

        // Mid-scan BLE ACL connect must NOT cancel Classic discovery.
        resetAudio();
        Os.connection.putExtra(EXTRA_TRANSPORT, TRANSPORT_LE);
        SystemClock.now = 350;
        BluetoothAdapter.connected = 0;
        BluetoothAdapter.started = BluetoothAdapter.cancelled = -1;
        Os.ended = false;
        Os.acl = true;
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()},
                new BluetoothDiscovery(), new BluetoothPairing(), 0);
        check(BluetoothAdapter.started == 350);
        check(BluetoothAdapter.cancelled >= 5120);

        // Mid-scan LE-only ACTION_CONNECTION_STATE_CHANGED must NOT cancel Classic discovery.
        resetAudio();
        Os.connection = new Intent(BluetoothAdapter.ACTION_CONNECTION_STATE_CHANGED)
                .putExtra(BluetoothAdapter.EXTRA_CONNECTION_STATE, BluetoothAdapter.STATE_CONNECTED)
                .putExtra(EXTRA_DEVICE, new BluetoothDevice(DEVICE_TYPE_LE));
        SystemClock.now = 350;
        BluetoothAdapter.connected = 0;
        BluetoothAdapter.started = BluetoothAdapter.cancelled = -1;
        Os.ended = false;
        Os.acl = true;
        BluetoothInquiry.scan(new Context(), new StructPollfd[]{new StructPollfd()},
                new BluetoothDiscovery(), new BluetoothPairing(), 0);
        check(BluetoothAdapter.started == 350);
        check(BluetoothAdapter.cancelled >= 5120);
    }
}
"""


class BluetoothInquiryTest(unittest.TestCase):
    def test_sightings_and_guest_deadline(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            for qualified, body in STUBS.items():
                package, name = qualified.rsplit(".", 1)
                base = " extends Exception" if name == "ErrnoException" else ""
                (folder / (name + ".java")).write_text(f"package {package}; public class {name}{base} {{{body}}}\n")
            (folder / "InquiryReplay.java").write_text(DRIVER)
            sources = [PANEL / "BluetoothDiscovery.java", PANEL / "BluetoothInquiry.java"]
            subprocess.run(["javac", "--release", "8", "-Xlint:-options", "-d", tmp,
                            *folder.glob("*.java"), *sources], check=True)
            subprocess.run(["java", "-cp", tmp, "dev.idroid.panel.InquiryReplay"], check=True, timeout=15)

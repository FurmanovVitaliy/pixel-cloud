"""networkmanager.py: on a bus of its own, libnm learns from it that the network is up."""
import os
import select
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
SCRIPT = HERE / "networkmanager.py"

try:
    from gi.repository import Gio, GLib
except ImportError:  # the image has it; a host without PyGObject skips
    Gio = GLib = None


@unittest.skipUnless(Gio and shutil.which("dbus-daemon"), "needs PyGObject and dbus-daemon")
class NetworkManager(unittest.TestCase):
    def setUp(self):
        # A unix socket path is short: the bus lives in a directory of its own under /tmp.
        self.dir = tempfile.mkdtemp(prefix="nm-", dir="/tmp")
        address = f"unix:path={self.dir}/bus"
        conf = (HERE / "system-bus.conf").read_text().replace("unix:path=/tmp/pixelcloud-system-bus", address)
        Path(self.dir, "bus.conf").write_text(conf)
        self.bus = subprocess.Popen(["dbus-daemon", "--config-file", f"{self.dir}/bus.conf", "--nofork"])
        for _ in range(50):
            if Path(self.dir, "bus").exists():
                break
            time.sleep(0.05)
        env = dict(os.environ, DBUS_SYSTEM_BUS_ADDRESS=address)
        self.nm = subprocess.Popen([sys.executable, str(SCRIPT)], env=env, stderr=subprocess.PIPE, text=True)
        # A bus that never answers must fail the test, not hang it.
        ready, _, _ = select.select([self.nm.stderr], [], [], 5)
        self.assertTrue(ready, "networkmanager.py said nothing in 5 s")
        self.assertIn("ready", self.nm.stderr.readline())
        self.conn = Gio.DBusConnection.new_for_address_sync(
            address, Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION, None, None)

    def tearDown(self):
        self.conn.close_sync(None)
        for p in (self.nm, self.bus):
            p.terminate()
            p.wait()
        self.nm.stderr.close()
        shutil.rmtree(self.dir)

    def call(self, path, iface, method, reply):
        for _ in range(50):
            try:
                return self.conn.call_sync("org.freedesktop.NetworkManager", path, iface, method, None,
                                           GLib.VariantType(reply), Gio.DBusCallFlags.NONE, 2000, None).unpack()
            except GLib.Error as err:  # the name is taken a moment after "ready"
                if "ServiceUnknown" not in str(err) and "NameHasNoOwner" not in str(err):
                    raise
                time.sleep(0.05)
        self.fail("NetworkManager never took its name")

    # libnm reads the whole picture from the object manager on /org/freedesktop. Steam looks for
    # a device: connected with none, it still waited 10 s before it signed in.
    def test_libnm_learns_the_network_is_up(self):
        (objects,) = self.call("/org/freedesktop", "org.freedesktop.DBus.ObjectManager", "GetManagedObjects",
                               "(a{oa{sa{sv}}})")
        nm = objects["/org/freedesktop/NetworkManager"]["org.freedesktop.NetworkManager"]
        self.assertEqual(nm["State"], 70)  # NM_STATE_CONNECTED_GLOBAL
        self.assertEqual(nm["Connectivity"], 4)  # NM_CONNECTIVITY_FULL
        self.assertTrue(nm["NetworkingEnabled"])

        (device,) = nm["Devices"]
        dev = objects[device]["org.freedesktop.NetworkManager.Device"]
        self.assertEqual(dev["DeviceType"], 1)  # ethernet
        self.assertEqual(dev["State"], 100)  # activated
        self.assertTrue(objects[device]["org.freedesktop.NetworkManager.Device.Wired"]["Carrier"])

        self.assertEqual(nm["PrimaryConnection"], dev["ActiveConnection"])
        active = objects[dev["ActiveConnection"]]["org.freedesktop.NetworkManager.Connection.Active"]
        self.assertEqual(active["State"], 2)  # activated
        self.assertEqual(active["Devices"], [device])
        self.assertIn(active["Connection"], objects)

    def test_libnm_gets_its_permissions(self):
        self.assertEqual(self.call("/org/freedesktop/NetworkManager", "org.freedesktop.NetworkManager",
                                   "GetPermissions", "(a{ss})"), ({},))


if __name__ == "__main__":
    unittest.main()

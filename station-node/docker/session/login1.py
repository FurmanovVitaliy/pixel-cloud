#!/usr/bin/env python3
"""logind of a steam mode session, on the session's own system bus (system-bus.conf).

Steam's power menu asks logind (org.freedesktop.login1) to sleep, power off or reboot. A session
has no system to put to sleep: told there is no sleep, Steam may leave it out of its menu; asked
anyway, the sleep ends at once, else Steam's screen stayed dark for good. Powering off and
rebooting end the session as Steam's own Exit does: Steam is shut down and the game with it.
Every call is logged: what Steam asks of logind is learnt from the session's log.

Usage: login1.py <Steam's directory>
"""

import os
import subprocess
import sys

from gi.repository import Gio, GLib

NAME = "org.freedesktop.login1"
PATH = "/org/freedesktop/login1"

XML = """
<node>
  <interface name="org.freedesktop.login1.Manager">
    <method name="Suspend"><arg type="b" direction="in"/></method>
    <method name="Hibernate"><arg type="b" direction="in"/></method>
    <method name="HybridSleep"><arg type="b" direction="in"/></method>
    <method name="SuspendThenHibernate"><arg type="b" direction="in"/></method>
    <method name="PowerOff"><arg type="b" direction="in"/></method>
    <method name="Reboot"><arg type="b" direction="in"/></method>
    <method name="CanSuspend"><arg type="s" direction="out"/></method>
    <method name="CanHibernate"><arg type="s" direction="out"/></method>
    <method name="CanHybridSleep"><arg type="s" direction="out"/></method>
    <method name="CanSuspendThenHibernate"><arg type="s" direction="out"/></method>
    <method name="CanPowerOff"><arg type="s" direction="out"/></method>
    <method name="CanReboot"><arg type="s" direction="out"/></method>
    <method name="Inhibit">
      <arg type="s" direction="in"/><arg type="s" direction="in"/>
      <arg type="s" direction="in"/><arg type="s" direction="in"/>
      <arg type="h" direction="out"/>
    </method>
    <signal name="PrepareForSleep"><arg type="b"/></signal>
    <signal name="PrepareForShutdown"><arg type="b"/></signal>
    <property name="PreparingForSleep" type="b" access="read"/>
    <property name="PreparingForShutdown" type="b" access="read"/>
  </interface>
</node>
"""

CAN = {
    "CanSuspend": "na",
    "CanHibernate": "na",
    "CanHybridSleep": "na",
    "CanSuspendThenHibernate": "na",
    "CanPowerOff": "yes",
    "CanReboot": "yes",
}
SLEEP = {"Suspend", "Hibernate", "HybridSleep", "SuspendThenHibernate"}


def log(msg):
    print(f"[login1] {msg}", file=sys.stderr, flush=True)


class Login1:
    def __init__(self, conn, steam_dir):
        self.conn = conn
        self.steam_dir = steam_dir
        # Inhibitor locks: Steam holds them while it prepares; the read ends stay open here.
        self.locks = []

    def emit(self, signal, value):
        self.conn.emit_signal(None, PATH, NAME + ".Manager", signal, GLib.Variant("(b)", (value,)))

    def call(self, conn, sender, path, iface, method, params, invocation):
        log(f"{method}{params.unpack() if params is not None else ()} from {sender}")
        if method in CAN:
            invocation.return_value(GLib.Variant("(s)", (CAN[method],)))
        elif method in SLEEP:
            invocation.return_value(None)
            # Steam waits for the end of the sleep it asked for: it comes at once.
            self.emit("PrepareForSleep", True)
            GLib.timeout_add(500, lambda: self.emit("PrepareForSleep", False) or False)
        elif method in ("PowerOff", "Reboot"):
            invocation.return_value(None)
            self.emit("PrepareForShutdown", True)
            log("ending the session: Steam is shut down")
            subprocess.Popen([os.path.join(self.steam_dir, "steam.sh"), "-shutdown"],
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        elif method == "Inhibit":
            read, write = os.pipe()
            self.locks.append(read)
            fds = Gio.UnixFDList.new_from_array([write])
            invocation.return_value_with_unix_fd_list(GLib.Variant("(h)", (0,)), fds)
        else:
            invocation.return_dbus_error("org.freedesktop.DBus.Error.UnknownMethod", method)

    def get(self, conn, sender, path, iface, prop):
        return GLib.Variant("b", False)


def main():
    steam_dir = sys.argv[1] if len(sys.argv) > 1 else "/opt/steam"
    conn = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
    service = Login1(conn, steam_dir)
    info = Gio.DBusNodeInfo.new_for_xml(XML)
    conn.register_object(PATH, info.interfaces[0], service.call, service.get, None)
    Gio.bus_own_name_on_connection(conn, NAME, Gio.BusNameOwnerFlags.NONE, None,
                                   lambda *_: log(f"lost {NAME}"))
    log("ready")
    GLib.MainLoop().run()


if __name__ == "__main__":
    main()

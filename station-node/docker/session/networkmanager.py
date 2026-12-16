#!/usr/bin/env python3
"""NetworkManager of a steam mode session, on the session's own system bus (system-bus.conf).

Steam signs in only once it has learnt that the network is up. It asks NetworkManager through
libnm, on the system bus; with none there, it waited ten seconds at each start before it gave up
and signed in anyway. The session's network is the station's, already up when the session starts:
here NetworkManager tells libnm it is connected, with no devices or connections of its own.

Usage: networkmanager.py
"""

import sys

from gi.repository import Gio, GLib

NAME = "org.freedesktop.NetworkManager"
PATH = "/org/freedesktop/NetworkManager"
ROOT = "/org/freedesktop"

# NM_STATE_CONNECTED_GLOBAL and NM_CONNECTIVITY_FULL.
CONNECTED_GLOBAL = 70
CONNECTIVITY_FULL = 4

XML = """
<node>
  <interface name="org.freedesktop.DBus.ObjectManager">
    <method name="GetManagedObjects">
      <arg type="a{oa{sa{sv}}}" direction="out"/>
    </method>
    <signal name="InterfacesAdded"><arg type="o"/><arg type="a{sa{sv}}"/></signal>
    <signal name="InterfacesRemoved"><arg type="o"/><arg type="as"/></signal>
  </interface>
  <interface name="org.freedesktop.NetworkManager">
    <method name="GetPermissions"><arg type="a{ss}" direction="out"/></method>
    <method name="GetDevices"><arg type="ao" direction="out"/></method>
    <method name="GetAllDevices"><arg type="ao" direction="out"/></method>
    <method name="CheckConnectivity"><arg type="u" direction="out"/></method>
    <method name="state"><arg type="u" direction="out"/></method>
    <signal name="CheckPermissions"/>
    <signal name="StateChanged"><arg type="u"/></signal>
    <property name="Devices" type="ao" access="read"/>
    <property name="AllDevices" type="ao" access="read"/>
    <property name="Checkpoints" type="ao" access="read"/>
    <property name="NetworkingEnabled" type="b" access="read"/>
    <property name="WirelessEnabled" type="b" access="read"/>
    <property name="WirelessHardwareEnabled" type="b" access="read"/>
    <property name="WwanEnabled" type="b" access="read"/>
    <property name="WwanHardwareEnabled" type="b" access="read"/>
    <property name="ActiveConnections" type="ao" access="read"/>
    <property name="PrimaryConnection" type="o" access="read"/>
    <property name="PrimaryConnectionType" type="s" access="read"/>
    <property name="Metered" type="u" access="read"/>
    <property name="ActivatingConnection" type="o" access="read"/>
    <property name="Startup" type="b" access="read"/>
    <property name="Version" type="s" access="read"/>
    <property name="Capabilities" type="au" access="read"/>
    <property name="State" type="u" access="read"/>
    <property name="Connectivity" type="u" access="read"/>
    <property name="ConnectivityCheckAvailable" type="b" access="read"/>
    <property name="ConnectivityCheckEnabled" type="b" access="read"/>
    <property name="GlobalDnsConfiguration" type="a{sv}" access="read"/>
  </interface>
</node>
"""

PROPERTIES = {
    "Devices": GLib.Variant("ao", []),
    "AllDevices": GLib.Variant("ao", []),
    "Checkpoints": GLib.Variant("ao", []),
    "NetworkingEnabled": GLib.Variant("b", True),
    "WirelessEnabled": GLib.Variant("b", False),
    "WirelessHardwareEnabled": GLib.Variant("b", False),
    "WwanEnabled": GLib.Variant("b", False),
    "WwanHardwareEnabled": GLib.Variant("b", False),
    "ActiveConnections": GLib.Variant("ao", []),
    "PrimaryConnection": GLib.Variant("o", "/"),
    "PrimaryConnectionType": GLib.Variant("s", ""),
    "Metered": GLib.Variant("u", 0),
    "ActivatingConnection": GLib.Variant("o", "/"),
    "Startup": GLib.Variant("b", False),
    "Version": GLib.Variant("s", "1.46.0"),
    "Capabilities": GLib.Variant("au", []),
    "State": GLib.Variant("u", CONNECTED_GLOBAL),
    "Connectivity": GLib.Variant("u", CONNECTIVITY_FULL),
    "ConnectivityCheckAvailable": GLib.Variant("b", False),
    "ConnectivityCheckEnabled": GLib.Variant("b", False),
    "GlobalDnsConfiguration": GLib.Variant("a{sv}", {}),
}


def log(msg):
    print(f"[networkmanager] {msg}", file=sys.stderr, flush=True)


def managed_objects():
    """The one object libnm learns of: NetworkManager itself, with all its properties."""
    return {PATH: {NAME: PROPERTIES}}


def call(conn, sender, path, iface, method, params, invocation):
    if method == "GetManagedObjects":
        invocation.return_value(GLib.Variant("(a{oa{sa{sv}}})", (managed_objects(),)))
    elif method == "GetPermissions":
        invocation.return_value(GLib.Variant("(a{ss})", ({},)))
    elif method in ("GetDevices", "GetAllDevices"):
        invocation.return_value(GLib.Variant("(ao)", ([],)))
    elif method == "CheckConnectivity":
        invocation.return_value(GLib.Variant("(u)", (CONNECTIVITY_FULL,)))
    elif method == "state":
        invocation.return_value(GLib.Variant("(u)", (CONNECTED_GLOBAL,)))
    else:
        log(f"{iface}.{method} from {sender}: unknown")
        invocation.return_dbus_error("org.freedesktop.DBus.Error.UnknownMethod", method)


def get(conn, sender, path, iface, prop):
    return PROPERTIES.get(prop)


def main():
    conn = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
    info = Gio.DBusNodeInfo.new_for_xml(XML)
    manager, nm = info.lookup_interface("org.freedesktop.DBus.ObjectManager"), info.lookup_interface(NAME)
    conn.register_object(ROOT, manager, call, None, None)
    conn.register_object(PATH, nm, call, get, None)
    Gio.bus_own_name_on_connection(conn, NAME, Gio.BusNameOwnerFlags.NONE, None,
                                   lambda *_: log(f"lost {NAME}"))
    log("ready")
    GLib.MainLoop().run()


if __name__ == "__main__":
    main()

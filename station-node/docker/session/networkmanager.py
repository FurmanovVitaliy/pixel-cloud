#!/usr/bin/env python3
"""NetworkManager of a steam mode session, on the session's own system bus (system-bus.conf).

Steam signs in only once it has learnt that the network is up. It asks NetworkManager through
libnm, on the system bus; with none there, it waited ten seconds at each start before it gave up
and signed in anyway. A NetworkManager that was connected but had no device did not do either:
Steam reads the whole picture once (the object manager on /org/freedesktop) and looks for a
device. The session's network is the station's, already up when the session starts: here
NetworkManager shows libnm one wired device, eth0, with its connection active.

Usage: networkmanager.py
"""

import sys

from gi.repository import Gio, GLib

NAME = "org.freedesktop.NetworkManager"
ROOT = "/org/freedesktop"
MANAGER = "/org/freedesktop/NetworkManager"
SETTINGS = MANAGER + "/Settings"
DEVICE = MANAGER + "/Devices/1"
ACTIVE = MANAGER + "/ActiveConnection/1"
CONNECTION = SETTINGS + "/1"
UUID = "6f1c5c3e-9b1a-4c4e-8f0a-3d2b7e5a9c10"

# NM_STATE_CONNECTED_GLOBAL, NM_CONNECTIVITY_FULL, NM_DEVICE_TYPE_ETHERNET,
# NM_DEVICE_STATE_ACTIVATED, NM_ACTIVE_CONNECTION_STATE_ACTIVATED.
CONNECTED_GLOBAL = 70
CONNECTIVITY_FULL = 4
DEVICE_ETHERNET = 1
DEVICE_ACTIVATED = 100
CONNECTION_ACTIVATED = 2


def v(sig, value):
    return GLib.Variant(sig, value)


# Every object libnm learns of, by path: its interfaces and their properties.
OBJECTS = {
    MANAGER: {
        "org.freedesktop.NetworkManager": {
            "Devices": v("ao", [DEVICE]),
            "AllDevices": v("ao", [DEVICE]),
            "Checkpoints": v("ao", []),
            "NetworkingEnabled": v("b", True),
            "WirelessEnabled": v("b", False),
            "WirelessHardwareEnabled": v("b", False),
            "WwanEnabled": v("b", False),
            "WwanHardwareEnabled": v("b", False),
            "ActiveConnections": v("ao", [ACTIVE]),
            "PrimaryConnection": v("o", ACTIVE),
            "PrimaryConnectionType": v("s", "802-3-ethernet"),
            "Metered": v("u", 4),  # NM_METERED_GUESS_NO
            "ActivatingConnection": v("o", "/"),
            "Startup": v("b", False),
            "Version": v("s", "1.46.0"),
            "Capabilities": v("au", []),
            "State": v("u", CONNECTED_GLOBAL),
            "Connectivity": v("u", CONNECTIVITY_FULL),
            "ConnectivityCheckAvailable": v("b", False),
            "ConnectivityCheckEnabled": v("b", False),
            "GlobalDnsConfiguration": v("a{sv}", {}),
        },
    },
    SETTINGS: {
        "org.freedesktop.NetworkManager.Settings": {
            "Connections": v("ao", [CONNECTION]),
            "Hostname": v("s", "pixelcloud"),
            "CanModify": v("b", False),
        },
    },
    CONNECTION: {
        "org.freedesktop.NetworkManager.Settings.Connection": {
            "Unsaved": v("b", False),
            "Flags": v("u", 0),
            "Filename": v("s", ""),
        },
    },
    DEVICE: {
        "org.freedesktop.NetworkManager.Device": {
            "Udi": v("s", "/sys/devices/virtual/net/eth0"),
            "Path": v("s", ""),
            "Interface": v("s", "eth0"),
            "IpInterface": v("s", "eth0"),
            "Driver": v("s", "veth"),
            "DriverVersion": v("s", ""),
            "FirmwareVersion": v("s", ""),
            "Capabilities": v("u", 3),  # NM_SUPPORTED, CARRIER_DETECT
            "State": v("u", DEVICE_ACTIVATED),
            "StateReason": v("(uu)", (DEVICE_ACTIVATED, 0)),
            "ActiveConnection": v("o", ACTIVE),
            "Ip4Config": v("o", "/"),
            "Dhcp4Config": v("o", "/"),
            "Ip6Config": v("o", "/"),
            "Dhcp6Config": v("o", "/"),
            "Managed": v("b", True),
            "Autoconnect": v("b", True),
            "FirmwareMissing": v("b", False),
            "NmPluginMissing": v("b", False),
            "DeviceType": v("u", DEVICE_ETHERNET),
            "AvailableConnections": v("ao", [CONNECTION]),
            "PhysicalPortId": v("s", ""),
            "Mtu": v("u", 1500),
            "Metered": v("u", 4),
            "Real": v("b", True),
            "Ip4Connectivity": v("u", CONNECTIVITY_FULL),
            "Ip6Connectivity": v("u", 1),  # NM_CONNECTIVITY_NONE
            "InterfaceFlags": v("u", 0x10001),  # UP, CARRIER
            "HwAddress": v("s", "02:00:00:00:00:01"),
            "Ports": v("ao", []),
        },
        "org.freedesktop.NetworkManager.Device.Wired": {
            "HwAddress": v("s", "02:00:00:00:00:01"),
            "PermHwAddress": v("s", "02:00:00:00:00:01"),
            "Speed": v("u", 1000),
            "S390Subchannels": v("as", []),
            "Carrier": v("b", True),
        },
    },
    ACTIVE: {
        "org.freedesktop.NetworkManager.Connection.Active": {
            "Connection": v("o", CONNECTION),
            "SpecificObject": v("o", "/"),
            "Id": v("s", "Wired connection 1"),
            "Uuid": v("s", UUID),
            "Type": v("s", "802-3-ethernet"),
            "Devices": v("ao", [DEVICE]),
            "State": v("u", CONNECTION_ACTIVATED),
            "StateFlags": v("u", 0),
            "Default": v("b", True),
            "Ip4Config": v("o", "/"),
            "Dhcp4Config": v("o", "/"),
            "Default6": v("b", False),
            "Ip6Config": v("o", "/"),
            "Dhcp6Config": v("o", "/"),
            "Vpn": v("b", False),
            "Controller": v("o", "/"),
        },
    },
}

# The connection's settings, as GetSettings gives them.
CONNECTION_SETTINGS = {
    "connection": {
        "id": v("s", "Wired connection 1"),
        "uuid": v("s", UUID),
        "type": v("s", "802-3-ethernet"),
        "interface-name": v("s", "eth0"),
    },
    "802-3-ethernet": {},
}

# The methods libnm may call, with their replies.
METHODS = {
    "org.freedesktop.NetworkManager": {
        "GetPermissions": ("a{ss}", lambda: ({},)),
        "GetDevices": ("ao", lambda: ([DEVICE],)),
        "GetAllDevices": ("ao", lambda: ([DEVICE],)),
        "CheckConnectivity": ("u", lambda: (CONNECTIVITY_FULL,)),
        "state": ("u", lambda: (CONNECTED_GLOBAL,)),
    },
    "org.freedesktop.NetworkManager.Settings": {
        "ListConnections": ("ao", lambda: ([CONNECTION],)),
    },
    "org.freedesktop.NetworkManager.Settings.Connection": {
        "GetSettings": ("a{sa{sv}}", lambda: (CONNECTION_SETTINGS,)),
    },
}


def log(msg):
    print(f"[networkmanager] {msg}", file=sys.stderr, flush=True)


def interface_xml(name, props):
    """The introspection of one interface: its properties, read-only, and its methods."""
    parts = [f'<interface name="{name}">']
    for method, (sig, _) in METHODS.get(name, {}).items():
        parts.append(f'<method name="{method}"><arg type="{sig}" direction="out"/></method>')
    for prop, value in props.items():
        parts.append(f'<property name="{prop}" type="{value.get_type_string()}" access="read"/>')
    parts.append("</interface>")
    return "".join(parts)


def managed_objects():
    return {path: dict(ifaces) for path, ifaces in OBJECTS.items()}


def call(conn, sender, path, iface, method, params, invocation):
    if iface == "org.freedesktop.DBus.ObjectManager" and method == "GetManagedObjects":
        invocation.return_value(v("(a{oa{sa{sv}}})", (managed_objects(),)))
        return
    reply = METHODS.get(iface, {}).get(method)
    if reply is None:
        log(f"{iface}.{method} on {path} from {sender}: unknown")
        invocation.return_dbus_error("org.freedesktop.DBus.Error.UnknownMethod", method)
        return
    sig, value = reply
    invocation.return_value(v(f"({sig})", value()))


def get(conn, sender, path, iface, prop):
    return OBJECTS[path][iface].get(prop)


MANAGER_XML = """
<node>
  <interface name="org.freedesktop.DBus.ObjectManager">
    <method name="GetManagedObjects"><arg type="a{oa{sa{sv}}}" direction="out"/></method>
    <signal name="InterfacesAdded"><arg type="o"/><arg type="a{sa{sv}}"/></signal>
    <signal name="InterfacesRemoved"><arg type="o"/><arg type="as"/></signal>
  </interface>
</node>
"""


def main():
    conn = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
    manager = Gio.DBusNodeInfo.new_for_xml(MANAGER_XML).interfaces[0]
    conn.register_object(ROOT, manager, call, None, None)
    for path, ifaces in OBJECTS.items():
        node = Gio.DBusNodeInfo.new_for_xml(
            "<node>" + "".join(interface_xml(name, props) for name, props in ifaces.items()) + "</node>")
        for info in node.interfaces:
            conn.register_object(path, info, call, get, None)
    Gio.bus_own_name_on_connection(conn, NAME, Gio.BusNameOwnerFlags.NONE, None,
                                   lambda *_: log(f"lost {NAME}"))
    log("ready")
    GLib.MainLoop().run()


if __name__ == "__main__":
    main()

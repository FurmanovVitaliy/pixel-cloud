#!/usr/bin/env python3
"""NetworkManager of a steam mode session, on the session's own system bus (system-bus.conf).

Steam's sign-in waits until it learns from NetworkManager, through libnm, that the network is up.
With no NetworkManager on the bus it waited ten seconds at every start, then signed in anyway.
Steam reads NetworkManager's objects once (the object manager on /org/freedesktop): a manager that
says it is connected but has no device, connection or IP configuration did not end the wait either.
Here NetworkManager shows the container's own network as a desktop's NetworkManager shows a wired
one: the device, its active connection and the connection's settings, and the IPv4 configuration
read from the container at start (address, gateway, name servers).

Usage: networkmanager.py
"""

import fcntl
import ipaddress
import socket
import struct
import sys

from gi.repository import Gio, GLib

NAME = "org.freedesktop.NetworkManager"
NM = "/org/freedesktop/NetworkManager"
DEVICE = NM + "/Devices/1"
ACTIVE = NM + "/ActiveConnection/1"
SETTINGS = NM + "/Settings"
CONNECTION = SETTINGS + "/1"
IP4 = NM + "/IP4Config/1"
IP6 = NM + "/IP6Config/1"
DHCP4 = NM + "/DHCP4Config/1"
DNS = NM + "/DnsManager"
UUID = "6f1c5c3e-9b1a-4c4e-8f0a-3d2b7e5a9c10"
ETHERNET = "802-3-ethernet"

# NM_STATE_CONNECTED_GLOBAL, NM_CONNECTIVITY_FULL and _NONE, NM_DEVICE_TYPE_ETHERNET,
# NM_DEVICE_STATE_ACTIVATED, NM_ACTIVE_CONNECTION_STATE_ACTIVATED, NM_METERED_GUESS_NO; the active
# connection's state flags: layer 2 and IPv4 ready; the interface's: up, lower up, carrier.
CONNECTED_GLOBAL = 70
CONNECTIVITY_FULL = 4
CONNECTIVITY_NONE = 1
DEVICE_ETHERNET = 1
DEVICE_ACTIVATED = 100
CONNECTION_ACTIVATED = 2
METERED_GUESS_NO = 4
LAYER2_AND_IPV4_READY = 0x4 | 0x8
INTERFACE_UP = 0x1 | 0x2 | 0x10000

SIOCGIFADDR, SIOCGIFNETMASK = 0x8915, 0x891B


def log(msg):
    print(f"[networkmanager] {msg}", file=sys.stderr, flush=True)


def v(sig, value):
    return GLib.Variant(sig, value)


def ifconfig(name, request):
    """An IPv4 address of the interface: its address or netmask, "" when it has none."""
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
            raw = fcntl.ioctl(s.fileno(), request, struct.pack("256s", name.encode()))
    except OSError:
        return ""
    return socket.inet_ntoa(raw[20:24])


def default_route():
    """The interface and gateway of the IPv4 default route, from /proc/net/route."""
    try:
        with open("/proc/net/route", encoding="ascii") as f:
            for line in f.readlines()[1:]:
                fields = line.split()
                if len(fields) > 2 and fields[1] == "00000000":
                    return fields[0], socket.inet_ntoa(struct.pack("<I", int(fields[2], 16)))
    except OSError:
        pass
    return "eth0", ""


def name_servers():
    """The IPv4 name servers of /etc/resolv.conf."""
    servers = []
    try:
        with open("/etc/resolv.conf", encoding="utf-8") as f:
            for line in f:
                fields = line.split()
                if len(fields) > 1 and fields[0] == "nameserver" and ipaddress.ip_address(fields[1]).version == 4:
                    servers.append(fields[1])
    except (OSError, ValueError):
        pass
    return servers


def sysfs(interface, name, default):
    try:
        with open(f"/sys/class/net/{interface}/{name}", encoding="ascii") as f:
            return f.read().strip() or default
    except OSError:
        return default


def as_u32(address):
    """An IPv4 address as NetworkManager's deprecated arrays give it: network order in a u32."""
    return struct.unpack("<I", socket.inet_aton(address))[0]


def network():
    """What the container's network is: interface, address, prefix, gateway, name servers, MAC, MTU."""
    interface, gateway = default_route()
    address = ifconfig(interface, SIOCGIFADDR)
    netmask = ifconfig(interface, SIOCGIFNETMASK)
    prefix = ipaddress.ip_network(f"0.0.0.0/{netmask}").prefixlen if netmask else 0
    mac = sysfs(interface, "address", "02:00:00:00:00:01").upper()
    mtu = int(sysfs(interface, "mtu", "1500"))
    return interface, address, prefix, gateway, name_servers(), mac, mtu


def objects(interface, address, prefix, gateway, servers, mac, mtu):
    """Every object libnm learns of, by path: its interfaces and their properties."""
    addresses = [{"address": v("s", address), "prefix": v("u", prefix)}] if address else []
    routes = []
    if address:
        subnet = ipaddress.ip_network(f"{address}/{prefix}", strict=False)
        routes = [{"dest": v("s", str(subnet.network_address)), "prefix": v("u", prefix), "metric": v("u", 100)}]
    if gateway:
        routes.append({"dest": v("s", "0.0.0.0"), "prefix": v("u", 0), "next-hop": v("s", gateway), "metric": v("u", 100)})

    return {
        NM: {
            NAME: {
                "Devices": v("ao", [DEVICE]),
                "AllDevices": v("ao", [DEVICE]),
                "Checkpoints": v("ao", []),
                "NetworkingEnabled": v("b", True),
                "WirelessEnabled": v("b", False),
                "WirelessHardwareEnabled": v("b", False),
                "WwanEnabled": v("b", False),
                "WwanHardwareEnabled": v("b", False),
                "RadioFlags": v("u", 0),
                "ActiveConnections": v("ao", [ACTIVE]),
                "PrimaryConnection": v("o", ACTIVE),
                "PrimaryConnectionType": v("s", ETHERNET),
                "Metered": v("u", METERED_GUESS_NO),
                "ActivatingConnection": v("o", "/"),
                "Startup": v("b", False),
                "Version": v("s", "1.46.0"),
                "Capabilities": v("au", []),
                "State": v("u", CONNECTED_GLOBAL),
                "Connectivity": v("u", CONNECTIVITY_FULL),
                "ConnectivityCheckAvailable": v("b", True),
                "ConnectivityCheckEnabled": v("b", True),
                "ConnectivityCheckUri": v("s", ""),
                "GlobalDnsConfiguration": v("a{sv}", {}),
            },
        },
        SETTINGS: {
            NAME + ".Settings": {
                "Connections": v("ao", [CONNECTION]),
                "Hostname": v("s", socket.gethostname()),
                "CanModify": v("b", False),
            },
        },
        CONNECTION: {
            NAME + ".Settings.Connection": {
                "Unsaved": v("b", False),
                "Flags": v("u", 0),
                "Filename": v("s", ""),
                "VersionId": v("t", 1),
            },
        },
        DEVICE: {
            NAME + ".Device": {
                "Udi": v("s", f"/sys/devices/virtual/net/{interface}"),
                "Path": v("s", ""),
                "Interface": v("s", interface),
                "IpInterface": v("s", interface),
                "Driver": v("s", "veth"),
                "DriverVersion": v("s", ""),
                "FirmwareVersion": v("s", ""),
                "Capabilities": v("u", 3),  # NM supported, carrier detect
                "Ip4Address": v("u", 0),
                "State": v("u", DEVICE_ACTIVATED),
                "StateReason": v("(uu)", (DEVICE_ACTIVATED, 0)),
                "ActiveConnection": v("o", ACTIVE),
                "Ip4Config": v("o", IP4),
                "Dhcp4Config": v("o", DHCP4),
                "Ip6Config": v("o", IP6),
                "Dhcp6Config": v("o", "/"),
                "Managed": v("b", True),
                "Autoconnect": v("b", True),
                "FirmwareMissing": v("b", False),
                "NmPluginMissing": v("b", False),
                "DeviceType": v("u", DEVICE_ETHERNET),
                "AvailableConnections": v("ao", [CONNECTION]),
                "PhysicalPortId": v("s", ""),
                "Mtu": v("u", mtu),
                "Metered": v("u", METERED_GUESS_NO),
                "LldpNeighbors": v("aa{sv}", []),
                "Real": v("b", True),
                "Ip4Connectivity": v("u", CONNECTIVITY_FULL),
                "Ip6Connectivity": v("u", CONNECTIVITY_NONE),
                "InterfaceFlags": v("u", INTERFACE_UP),
                "HwAddress": v("s", mac),
                "Ports": v("ao", []),
            },
            NAME + ".Device.Statistics": {
                "RefreshRateMs": v("u", 0),
                "TxBytes": v("t", 0),
                "RxBytes": v("t", 0),
            },
            NAME + ".Device.Wired": {
                "HwAddress": v("s", mac),
                "PermHwAddress": v("s", mac),
                "Speed": v("u", 1000),
                "S390Subchannels": v("as", []),
                "Carrier": v("b", True),
            },
        },
        ACTIVE: {
            NAME + ".Connection.Active": {
                "Connection": v("o", CONNECTION),
                "SpecificObject": v("o", "/"),
                "Id": v("s", "Wired connection 1"),
                "Uuid": v("s", UUID),
                "Type": v("s", ETHERNET),
                "Devices": v("ao", [DEVICE]),
                "State": v("u", CONNECTION_ACTIVATED),
                "StateFlags": v("u", LAYER2_AND_IPV4_READY),
                "Default": v("b", True),
                "Ip4Config": v("o", IP4),
                "Dhcp4Config": v("o", DHCP4),
                "Default6": v("b", False),
                "Ip6Config": v("o", IP6),
                "Dhcp6Config": v("o", "/"),
                "Vpn": v("b", False),
                "Controller": v("o", "/"),
                "Master": v("o", "/"),
            },
        },
        IP4: {
            NAME + ".IP4Config": {
                "Addresses": v("aau", [[as_u32(address), prefix, as_u32(gateway) if gateway else 0]] if address else []),
                "AddressData": v("aa{sv}", addresses),
                "ClatAddress": v("s", ""),
                "Gateway": v("s", gateway),
                "Routes": v("aau", []),
                "RouteData": v("aa{sv}", routes),
                "NameserverData": v("aa{sv}", [{"address": v("s", s)} for s in servers]),
                "Nameservers": v("au", [as_u32(s) for s in servers]),
                "Domains": v("as", []),
                "Searches": v("as", []),
                "DnsOptions": v("as", []),
                "DnsPriority": v("i", 100),
                "WinsServerData": v("as", []),
                "WinsServers": v("au", []),
            },
        },
        IP6: {
            NAME + ".IP6Config": {
                "Addresses": v("a(ayuay)", []),
                "AddressData": v("aa{sv}", []),
                "ClatAddress": v("s", ""),
                "ClatPref64": v("s", ""),
                "Gateway": v("s", ""),
                "Routes": v("a(ayuayu)", []),
                "RouteData": v("aa{sv}", []),
                "Nameservers": v("aay", []),
                "Domains": v("as", []),
                "Searches": v("as", []),
                "DnsOptions": v("as", []),
                "DnsPriority": v("i", 100),
            },
        },
        DHCP4: {
            NAME + ".DHCP4Config": {
                "Options": v("a{sv}", {"ip_address": v("s", address)} if address else {}),
            },
        },
        DNS: {
            NAME + ".DnsManager": {
                "Mode": v("s", "default"),
                "RcManager": v("s", "unmanaged"),
                "Configuration": v("aa{sv}", [{"nameservers": v("as", servers), "interface": v("s", interface),
                                               "priority": v("i", 100), "vpn": v("b", False)}] if servers else []),
            },
        },
    }


# The methods libnm may call, with their replies.
METHODS = {
    NAME: {
        "GetPermissions": ("a{ss}", lambda: ({},)),
        "GetDevices": ("ao", lambda: ([DEVICE],)),
        "GetAllDevices": ("ao", lambda: ([DEVICE],)),
        "CheckConnectivity": ("u", lambda: (CONNECTIVITY_FULL,)),
        "state": ("u", lambda: (CONNECTED_GLOBAL,)),
    },
    NAME + ".Settings": {
        "ListConnections": ("ao", lambda: ([CONNECTION],)),
    },
    NAME + ".Settings.Connection": {
        "GetSettings": ("a{sa{sv}}", lambda: ({
            "connection": {"id": v("s", "Wired connection 1"), "uuid": v("s", UUID), "type": v("s", ETHERNET)},
            ETHERNET: {},
        },)),
    },
}

MANAGER_XML = (
    '<node><interface name="org.freedesktop.DBus.ObjectManager">'
    '<method name="GetManagedObjects"><arg type="a{oa{sa{sv}}}" direction="out"/></method>'
    '<signal name="InterfacesAdded"><arg type="o"/><arg type="a{sa{sv}}"/></signal>'
    '<signal name="InterfacesRemoved"><arg type="o"/><arg type="as"/></signal>'
    "</interface></node>"
)


def interface_xml(name, props):
    """The introspection of one interface: its methods and its properties, read-only."""
    parts = [f'<interface name="{name}">']
    for method, (sig, _) in METHODS.get(name, {}).items():
        parts.append(f'<method name="{method}"><arg type="{sig}" direction="out"/></method>')
    for prop, value in props.items():
        parts.append(f'<property name="{prop}" type="{value.get_type_string()}" access="read"/>')
    parts.append("</interface>")
    return "".join(parts)


def serve(conn, objs):
    def call(_conn, sender, path, iface, method, _params, invocation):
        if method == "GetManagedObjects":
            invocation.return_value(v("(a{oa{sa{sv}}})", ({p: {i: dict(pr) for i, pr in ifs.items()} for p, ifs in objs.items()},)))
            return
        reply = METHODS.get(iface, {}).get(method)
        if reply is None:
            log(f"{iface}.{method} on {path} from {sender}: unknown")
            invocation.return_dbus_error("org.freedesktop.DBus.Error.UnknownMethod", method)
            return
        sig, value = reply
        invocation.return_value(v(f"({sig})", value()))

    def get(_conn, _sender, path, iface, prop):
        return objs[path][iface].get(prop)

    conn.register_object("/org/freedesktop", Gio.DBusNodeInfo.new_for_xml(MANAGER_XML).interfaces[0], call, None, None)
    for path, ifaces in objs.items():
        node = Gio.DBusNodeInfo.new_for_xml("<node>" + "".join(interface_xml(n, p) for n, p in ifaces.items()) + "</node>")
        for info in node.interfaces:
            conn.register_object(path, info, call, get, None)


def main():
    conn = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
    interface, address, prefix, gateway, servers, mac, mtu = network()
    serve(conn, objects(interface, address, prefix, gateway, servers, mac, mtu))
    Gio.bus_own_name_on_connection(conn, NAME, Gio.BusNameOwnerFlags.NONE, None, lambda *_: log(f"lost {NAME}"))
    log(f"ready: {interface} {address}/{prefix} via {gateway or '-'}")
    GLib.MainLoop().run()


if __name__ == "__main__":
    main()

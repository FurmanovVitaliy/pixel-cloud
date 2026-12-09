// Station runs a gaming PC's station: it registers with the hub, runs the hub's play sessions in
// containers and streams them to the players' browsers. With a first argument of install, update,
// self-update, uninstall, status or session-net it runs the installer's command instead.
//
// Usage:
//
//	station -config <file>            (or CONFIG_PATH)
//	pixel-cloud-station install -code <install code>
package main

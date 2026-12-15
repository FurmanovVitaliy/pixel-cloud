package install

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/template"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	resources "github.com/FurmanovVitaliy/pixel-cloud/station-node/config"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/steamproxy"
)

//go:embed files
var files embed.FS

// Where an installed station lives.
const (
	serviceName = "pixel-cloud-station"
	serviceUser = "pixelcloud"
	// gameUser runs the games: not in the docker group, so a game that escapes its container
	// is not root. The station shares the players' data with it through its group.
	gameUser   = "pixelcloud-game"
	etcDir     = "/etc/pixel-cloud-station"
	optDir     = "/opt/pixel-cloud-station"
	varDir     = "/var/lib/pixel-cloud-station"
	binaryPath = optDir + "/pixel-cloud-station"
	configPath = etcDir + "/config.yaml"
	statePath  = etcDir + "/install.json"
	caPath     = etcDir + "/hub-ca.pem"
	unitPath   = "/etc/systemd/system/" + serviceName + ".service"
	// updateName runs self-update from a timer.
	updateName      = serviceName + "-update"
	updateUnitPath  = "/etc/systemd/system/" + updateName + ".service"
	updateTimerPath = "/etc/systemd/system/" + updateName + ".timer"
	wgInterface     = "pixelcloud"
	wgPath          = "/etc/wireguard/" + wgInterface + ".conf"
	udevPath        = steamproxy.UdevPath
	modulesPath     = "/etc/modules-load.d/pixel-cloud.conf"
	defaultUsers    = varDir + "/users"
	// keysDir keeps the station's private key; it never leaves this PC.
	keysDir   = etcDir + "/keys"
	wgKeyPath = keysDir + "/wireguard.key"
	// stationKeysDir keeps the keys the service itself uses in sessions, readable by its group; the
	// WireGuard key stays in keysDir, root's alone.
	stationKeysDir = etcDir + "/station-keys"
	// dtlsCertPath holds the persistent DTLS certificate and its key.
	dtlsCertPath = stationKeysDir + "/dtls.pem"
	ownerPubPath = etcDir + "/owner.pub"
)

// state is what later commands need to know of the installation.
type state struct {
	Name      string `json:"name"`
	HubTarget string `json:"hub_target"`
	Image     string `json:"image"`
	UsersDir  string `json:"users_dir"`
	// Site is where self-update takes the owner's new version from.
	Site string `json:"site,omitempty"`
}

type configValues struct {
	HubTarget, HubCA, Image, UsersDir, RenderNode string
	ControllersDir, ListenersFile, DTLSCert       string
	IdentityKey                                   string
	Catalogs                                      []string
	// SteamLibraries are the Steam libraries of the steam mode; Catalogs serve circle.
	SteamLibraries []string
	MaxSessions    int
}

func (v configValues) answers() *answers {
	return &answers{Catalogs: v.Catalogs, SteamLibraries: v.SteamLibraries, MaxSessions: v.MaxSessions, UsersDir: v.UsersDir}
}

func (a answers) apply(v *configValues) {
	v.Catalogs, v.SteamLibraries, v.MaxSessions, v.UsersDir = a.Catalogs, a.SteamLibraries, a.MaxSessions, a.UsersDir
}

func confirmOwnHardware(host *Host, ownHardware bool, code string) error {
	if ownHardware || code == "" {
		return nil
	}

	host.say("Security notice: a station holds player data during a session (and Steam sign-in in Steam mode). Run it only on hardware you own; rented or third-party PCs are unsupported.")

	ans := strings.TrimSpace(host.ask("Confirm this PC is hardware you own (yes/no)", "no"))
	if !strings.EqualFold(ans, "yes") {
		return errors.New("aborted: a station may run only on hardware you own")
	}

	return nil
}

// answer fills the owner's answers in: a run without a code that picks up an earlier wait takes
// the answers given then, so the owner is not asked twice; any other run asks.
func (h *Host) answer(values *configValues, resuming bool, games, steam string, slots int, usersDir string) error {
	if saved, err := h.readEnrollment(); resuming && err == nil && saved.Answers != nil {
		saved.Answers.apply(values)
		h.say("using the answers given when this PC asked to be let in")

		return nil
	}

	return h.askValues(values, games, steam, slots, usersDir)
}

// Install sets the station up once the owner accepts it: the questions first, then the code,
// then the wait.
func Install(host *Host, args []string) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	code := flags.String("code", "", "the install code from your account page")
	site := flags.String("site", siteURL, "the site's address")
	name := flags.String("name", defaultName(), "the station's name: lowercase letters, digits and dashes")
	games := flags.String("games", "", "folders with games for the circle mode, comma-separated")
	steam := flags.String("steam-libraries", "", `Steam libraries for the steam mode (folders with steamapps/), comma-separated; "none" for none`)
	slots := flags.Int("slots", 0, "players this PC serves at once")
	usersDir := flags.String("users-dir", "", "where the players' data lives; default "+defaultUsers)

	memory := flags.String("users-memory", defaultMemory, `the most memory the players' data may take, e.g. 4G or 25%; "off" keeps it on disk`)
	ownHardware := flags.Bool("own-hardware", false, "confirm this PC is hardware you own (rented or third-party PCs are unsupported)")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if err := checkMemory(*memory); err != nil {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}

	if requireRootErr := host.requireRoot(); requireRootErr != nil {
		return requireRootErr
	}

	if _, keyErr := builtInOwnerKey(); keyErr != nil {
		return keyErr
	}

	renderNode, err := host.checkHost()
	if err != nil {
		return err
	}

	values := configValues{
		HubCA:          caPath,
		RenderNode:     renderNode,
		ControllersDir: etcDir + "/inputs/controllers",
		ListenersFile:  etcDir + "/listeners/listeners.json",
		DTLSCert:       dtlsCertPath,
		IdentityKey:    identityKeyPath,
	}

	if confirmErr := confirmOwnHardware(host, *ownHardware, *code); confirmErr != nil {
		return confirmErr
	}

	if askErr := host.answer(&values, *code == "", *games, *steam, *slots, *usersDir); askErr != nil {
		return askErr
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tun, err := host.enroll(ctx, *code, *site, *name, values.answers())
	if err != nil {
		return err
	}

	values.HubTarget, values.Image = tun.HubTarget, tun.Image

	steps := []struct {
		name string
		do   func() error
	}{
		{"service user", host.ensureUser},
		{"station keys", host.ownStationKeys},
		{"virtual gamepads (/dev/uinput)", host.allowUinput},
		{"files", func() error { return host.writeStation(exe, tun, values) }},
		{"players' data directory", func() error { return host.ownedDir(values.UsersDir) }},
		{"players' data in memory", func() error { return host.usersInMemory(values.UsersDir, *memory) }},
		{"WireGuard tunnel", func() error { return host.startTunnel(tun) }},
		{"firewall", func() error { host.openFirewall(); return nil }},
		{"session network", host.setUpSessionNet},
		{"session image", func() error {
			if err := host.trustRegistry(tun.Image); err != nil {
				return err
			}

			return host.pullImage(tun.Image)
		}},
		{"service", host.startService},
	}
	for _, step := range steps {
		host.say("- %s", step.name)

		if err := step.do(); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}

	host.warnUnreadable(values.Catalogs)
	host.say("installed: the station %q connects to the hub at %s", tun.Name, tun.HubTarget)
	host.say("check it with: sudo %s status", binaryPath)

	_ = os.Remove(host.path(enrollPath))

	return nil
}

// askValues fills in what the operator decides: the game folders, the number of players and
// the players' data directory, asking for what the flags left out.
func (h *Host) askValues(values *configValues, games, steam string, slots int, usersDir string) error {
	var err error
	if values.Catalogs, err = h.askCatalogs(games); err != nil {
		return err
	}

	if values.SteamLibraries, err = h.askSteamLibraries(steam); err != nil {
		return err
	}

	if values.MaxSessions = slots; values.MaxSessions <= 0 {
		values.MaxSessions, err = strconv.Atoi(h.ask("How many players may play on this PC at once", "1"))
		if err != nil || values.MaxSessions <= 0 {
			return errors.New("the number of players must be a positive number")
		}
	}

	if values.UsersDir = usersDir; values.UsersDir == "" {
		values.UsersDir = h.ask("Where to keep the players' data", defaultUsers)
	}

	if !filepath.IsAbs(values.UsersDir) {
		return errors.New("the players' data directory must be an absolute path")
	}

	return nil
}

// Update replaces the installed binary with this one and restarts the station; the
// configuration and the players' data stay.
func Update(host *Host, args []string) error {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}

	if err := host.requireRoot(); err != nil {
		return err
	}

	st, err := host.readState()
	if err != nil {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// The key that installed the station decides, not the one the new binary carries.
	owner, err := host.installedOwnerKey()
	if err != nil {
		return err
	}

	if verifyFileErr := trust.VerifyFile(exe, owner); verifyFileErr != nil {
		return verifyFileErr
	}

	if err := firstError(
		func() error { return host.installBinary(exe) },
		host.writeResources,
		host.writeUnits,
		func() error { return host.trustRegistry(st.Image) },
		func() error { return host.pullImage(st.Image) },
		func() error { host.openFirewall(); return nil },
		host.setUpSessionNet,
		host.allowUinput,
		func() error { return host.run("systemctl", "daemon-reload") },
		func() error { return host.run("systemctl", "enable", "--now", updateName+".timer") },
		func() error { return host.run("systemctl", "restart", serviceName) },
	); err != nil {
		return err
	}

	host.say("updated")

	return nil
}

// Uninstall removes the station; the players' data only when asked.
func Uninstall(host *Host, args []string) error {
	flags := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	yes := flags.Bool("yes", false, "do not ask for confirmation")

	purge := flags.Bool("purge", false, "also delete the players' data and the service user")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if err := host.requireRoot(); err != nil {
		return err
	}

	st, _ := host.readState()
	if !*yes && !host.confirm("Remove the PixelCloud station from this PC?") {
		return errors.New("canceled")
	}

	if !*purge && !*yes && st.UsersDir != "" {
		*purge = host.confirm(fmt.Sprintf("Also delete the players' data in %s? Without it the hub still keeps their last copy", st.UsersDir))
	}

	// Stopping uploads the players' data to the hub first.
	_ = host.run("systemctl", "disable", "--now", updateName+".timer")
	_ = host.run("systemctl", "disable", "--now", serviceName)
	_ = host.run("systemctl", "disable", "--now", "wg-quick@"+wgInterface)
	host.removeSessionNet()
	host.closeFirewall()

	if st.UsersDir != "" {
		if err := host.usersOnDiskAgain(st.UsersDir); err != nil {
			return err
		}
	}

	if err := host.removeAll(unitPath, updateUnitPath, updateTimerPath, netUnitPath, wgPath, udevPath, modulesPath, optDir, etcDir); err != nil {
		return err
	}

	_ = host.run("systemctl", "daemon-reload")

	if *purge {
		if err := host.purge(st.UsersDir); err != nil {
			return err
		}
	}

	host.say("removed")

	return nil
}

// purge deletes the players' data and the station's state, and the station's users.
func (h *Host) purge(usersDir string) error {
	if usersDir != "" {
		if err := h.remove(usersDir); err != nil {
			return err
		}
	}

	if err := h.remove(varDir); err != nil {
		return err
	}

	_ = h.run("userdel", serviceUser)
	_ = h.run("userdel", gameUser)

	return nil
}

// removeAll removes the paths in order and stops at the first failure.
func (h *Host) removeAll(paths ...string) error {
	for _, p := range paths {
		if err := h.remove(p); err != nil {
			return err
		}
	}

	return nil
}

// firstError runs the steps in order and returns the first error.
func firstError(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

// Status tells whether the station runs and reaches the hub.
func Status(host *Host, args []string) error {
	st, err := host.readState()
	if err != nil {
		return err
	}

	service, _ := host.output("systemctl", "is-active", serviceName)
	tunnel, _ := host.output("systemctl", "is-active", "wg-quick@"+wgInterface)
	host.say("station %q", st.Name)
	host.say("service:   %s", service)
	host.say("tunnel:    %s%s", tunnel, host.handshakeAge())

	hub := "reachable"
	if conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(context.Background(), "tcp", st.HubTarget); err != nil {
		hub = "unreachable: " + err.Error()
	} else {
		_ = conn.Close()
	}

	host.say("hub:       %s (%s)", st.HubTarget, hub)

	if service != "active" {
		host.say("logs:      journalctl -u %s -n 50", serviceName)
	}

	return nil
}

func (h *Host) requireRoot() error {
	if h.DryRun || os.Geteuid() == 0 {
		return nil
	}

	return errors.New("run it with sudo")
}

// checkHost finds what a station needs on the host and returns the GPU's render node.
func (h *Host) checkHost() (string, error) {
	var missing []string

	for _, tool := range []string{"docker", "wg-quick", "systemctl"} {
		if !h.check("which", tool) {
			missing = append(missing, tool)
		}
	}

	if len(missing) > 0 {
		return "", fmt.Errorf("install first: %s (wg-quick comes with wireguard-tools)", strings.Join(missing, ", "))
	}

	if !h.check("docker", "info") {
		return "", errors.New("docker is installed but not running: sudo systemctl enable --now docker")
	}

	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	if len(nodes) == 0 {
		if h.DryRun {
			return "/dev/dri/renderD128", nil
		}

		return "", errors.New("no GPU render node (/dev/dri/renderD*): is the GPU driver loaded?")
	}

	node := nodes[0]
	if len(nodes) > 1 {
		node = h.ask("Several GPUs found ("+strings.Join(nodes, ", ")+"); which one to stream from", nodes[0])
	}

	return node, nil
}

func (h *Host) askCatalogs(given string) ([]string, error) {
	if given == "" {
		given = h.ask("Folders with games for the circle mode, comma-separated", "")
	}

	catalogs, err := folders(given)
	if err != nil {
		return nil, err
	}

	if len(catalogs) == 0 {
		return nil, errors.New("at least one folder with games is needed")
	}

	return catalogs, nil
}

// askSteamLibraries asks for the Steam libraries of the steam mode: each a folder
// with steamapps/ in it, or that steamapps/ itself, which stands for its parent. None
// is an answer: the station then brings no Steam games.
func (h *Host) askSteamLibraries(given string) ([]string, error) {
	if given == "" {
		given = h.ask(`Steam libraries for the steam mode (folders with steamapps/), comma-separated, or "none"`, "none")
	}

	if strings.TrimSpace(given) == "none" {
		return nil, nil
	}

	libraries, err := folders(given)
	if err != nil {
		return nil, err
	}

	for i, dir := range libraries {
		if !isDir(filepath.Join(dir, "steamapps")) && filepath.Base(dir) == "steamapps" {
			dir = filepath.Dir(dir)
			libraries[i] = dir
		}

		if !isDir(filepath.Join(dir, "steamapps")) {
			return nil, fmt.Errorf("%s: no steamapps folder in it, not a Steam library", dir)
		}
	}

	return libraries, nil
}

// isDir tells whether dir is an existing folder.
func isDir(dir string) bool {
	info, err := os.Stat(dir)

	return err == nil && info.IsDir()
}

// folders splits a comma-separated list of existing absolute folders.
func folders(given string) ([]string, error) {
	var out []string

	for dir := range strings.SplitSeq(given, ",") {
		if dir = strings.TrimSpace(dir); dir == "" {
			continue
		}

		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("%s: use an absolute path", dir)
		}

		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s: not a folder", dir)
		}

		out = append(out, dir)
	}

	return out, nil
}

// ensureUser makes the user the station runs as, which may use Docker and the GPU, and the
// user the games run as, which may not use Docker. The station is in the game's group
// to share the players' data with it.
func (h *Host) ensureUser() error {
	// The game's home is its player's directory inside the container; it has none here.
	for _, u := range []struct{ name, home string }{{serviceUser, varDir}, {gameUser, "/nonexistent"}} {
		if h.check("id", "-u", u.name) {
			continue
		}

		if err := h.run("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", u.home, "--shell", "/usr/sbin/nologin", u.name); err != nil {
			return err
		}
	}

	groups := []string{"docker", gameUser}

	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	for _, node := range nodes {
		if group := groupOf(node); group != "" && group != "root" {
			groups = append(groups, group)
		}
	}

	return h.run("usermod", "--append", "--groups", strings.Join(groups, ","), serviceUser)
}

func groupOf(p string) string {
	info, err := os.Stat(p)
	if err != nil {
		return ""
	}

	sys, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}

	group, err := user.LookupGroupId(strconv.Itoa(int(sys.Gid)))
	if err != nil {
		return ""
	}

	return group.Name
}

// allowUinput loads uinput and cuse at boot and gives the station's group the devices.
// The same rule keeps a steam session's virtual devices off the owner's seat and publishes
// their event nodes. Update runs this too: a restart of the service does not.
func (h *Host) allowUinput() error {
	if err := h.writeFile(modulesPath, []byte("uinput\ncuse\n"), 0o644); err != nil {
		return err
	}

	if err := h.writeFile(udevPath, []byte(steamproxy.UdevRule(serviceUser, gameUser)), 0o644); err != nil {
		return err
	}

	if err := h.writeFile(steamproxy.PublishPath, []byte(steamproxy.PublishScript(gameUser)), 0o755); err != nil {
		return err
	}

	if err := h.writeFile(steamproxy.TmpfilesPath, []byte(steamproxy.Tmpfiles(serviceUser, gameUser)), 0o644); err != nil {
		return err
	}

	if err := h.run("systemd-tmpfiles", "--create", steamproxy.TmpfilesPath); err != nil {
		return err
	}

	if err := h.run("modprobe", "uinput"); err != nil {
		return err
	}

	if err := h.run("modprobe", "cuse"); err != nil {
		return err
	}

	_ = h.run("udevadm", "control", "--reload-rules")

	if err := h.run("udevadm", "trigger", "--subsystem-match=misc", "--sysname-match=uinput"); err != nil {
		return err
	}

	if err := h.run("udevadm", "trigger", "--subsystem-match=misc", "--sysname-match=cuse"); err != nil {
		return err
	}

	_ = h.run("udevadm", "settle")
	h.openDeviceACL("/dev/uinput", "gamepads will not work until this PC restarts")
	h.openDeviceACL("/dev/cuse", "steam input will stay off until this PC restarts")

	return nil
}

// openDeviceACL lets the station's group through an ACL the device already carries. Where
// another rule tags the device for the logged-in user (uaccess: Steam, a desktop's own rule),
// the device has an ACL whose group entry is empty, and MODE in the udev rule then only widens
// the ACL's mask. A device made at boot gets the group's bits before any ACL, so
// this is for the running system only.
func (h *Host) openDeviceACL(node, warning string) {
	writable := func() bool {
		return h.check("runuser", "-u", serviceUser, "--", "test", "-w", node)
	}
	if writable() {
		return
	}

	_ = h.run("setfacl", "-m", "g::rw", node)

	if !writable() {
		h.say("warning: the station's user %q cannot open %s; %s", serviceUser, node, warning)
	}
}

// openEtcDir makes etcDir one the service user can enter: the secrets under it are closed by
// their own modes. It also opens a directory an older request left closed.
func (h *Host) openEtcDir() error {
	//nolint:gosec // G301: /etc and /opt directories keep the usual 0755 mode
	if err := os.MkdirAll(h.path(etcDir), 0o755); err != nil {
		return err
	}

	//nolint:gosec // G302: /etc directories keep the usual 0755 mode
	return os.Chmod(h.path(etcDir), 0o755)
}

// writeStation lays out the binary, the configuration and the resource descriptions.
func (h *Host) writeStation(exe string, tun tunnel, values configValues) error {
	if err := h.installBinary(exe); err != nil {
		return err
	}

	if err := h.openEtcDir(); err != nil {
		return err
	}

	if err := h.writeResources(); err != nil {
		return err
	}

	if err := h.writeFile(caPath, []byte(tun.HubCA), 0o644); err != nil {
		return err
	}

	owner, err := builtInOwnerKey()
	if err != nil {
		return err
	}

	if writeFileErr := h.writeFile(ownerPubPath, []byte(base64.StdEncoding.EncodeToString(owner)+"\n"), 0o644); writeFileErr != nil {
		return writeFileErr
	}

	config, err := renderConfig(values)
	if err != nil {
		return err
	}

	if writeFileErr := h.writeFile(configPath, config, 0o644); writeFileErr != nil {
		return writeFileErr
	}

	st, err := json.MarshalIndent(state{Name: tun.Name, HubTarget: tun.HubTarget, Image: tun.Image, UsersDir: values.UsersDir, Site: tun.Site}, "", "  ")
	if err != nil {
		return err
	}

	if err := h.writeFile(statePath, st, 0o644); err != nil {
		return err
	}

	return h.writeUnits()
}

// writeUnits writes the station's unit and the timer that keeps it up to date.
func (h *Host) writeUnits() error {
	return firstError(
		func() error { return h.writeEmbedded("files/pixel-cloud-station.service", unitPath, 0o644) },
		func() error { return h.writeEmbedded("files/"+updateName+".service", updateUnitPath, 0o644) },
		func() error { return h.writeEmbedded("files/"+updateName+".timer", updateTimerPath, 0o644) },
	)
}

// installBinary copies this binary into place.
func (h *Host) installBinary(exe string) error {
	//nolint:gosec // G301: /etc and /opt directories keep the usual 0755 mode
	if err := os.MkdirAll(h.path(optDir), 0o755); err != nil {
		return err
	}

	//nolint:gosec // G304: the path is the operator's command-line argument or the station's own file
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}

	tmp := h.path(binaryPath) + ".new"
	//nolint:gosec // G306: the station binary must be executable
	if writeErr := os.WriteFile(tmp, data, 0o755); writeErr != nil {
		return writeErr
	}

	if renameErr := os.Rename(tmp, h.path(binaryPath)); renameErr != nil {
		return renameErr
	}
	// The signature goes along: self-update tells the installed version by it. Without one the
	// next self-update takes the site's binary.
	//nolint:gosec // G304: the signature next to the station's own binary
	sig, err := os.ReadFile(exe + ".sig")
	if err != nil {
		_ = os.Remove(h.path(binaryPath + ".sig"))
		return nil //nolint:nilerr // a binary without a signature installs; self-update replaces it
	}

	return h.writeFile(binaryPath+".sig", sig, 0o644)
}

func (h *Host) writeResources() error {
	return fs.WalkDir(resources.Resources, ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := resources.Resources.ReadFile(p)
		if err != nil {
			return err
		}

		return h.writeFile(path.Join(etcDir, p), data, 0o644)
	})
}

func (h *Host) writeEmbedded(name, to string, mode os.FileMode) error {
	data, err := files.ReadFile(name)
	if err != nil {
		return err
	}

	return h.writeFile(to, data, mode)
}

func renderConfig(values configValues) ([]byte, error) {
	text, err := files.ReadFile("files/config.yaml.tmpl")
	if err != nil {
		return nil, err
	}

	tmpl, err := template.New("config").Funcs(template.FuncMap{
		// A JSON string is a YAML double-quoted scalar.
		"q": func(s string) string { b, _ := json.Marshal(s); return string(b) },
	}).Parse(string(text))
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	if err := tmpl.Execute(&out, values); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// ownedDir makes the players' data directory and the station's working directory, owned by
// the station's user. The game's group gets only each player's own directory, from the station
// when a session starts: the players' data directory stays closed to it.
func (h *Host) ownedDir(dir string) error {
	for _, d := range []string{varDir, dir} {
		if err := os.MkdirAll(h.path(d), 0o750); err != nil {
			return err
		}
	}

	return h.run("chown", serviceUser+":"+serviceUser, h.path(varDir), h.path(dir))
}

// startTunnel writes the station's WireGuard configuration from its own private key and what
// the hub gave it, and brings the tunnel up.
func (h *Host) startTunnel(tun tunnel) error {
	private, err := readSecretText(h.path(wgKeyPath))
	if err != nil {
		return err
	}

	addr, err := netip.ParseAddr(tun.Address)
	if err != nil {
		return err
	}

	hub, err := netip.ParseAddrPort(tun.HubTarget)
	if err != nil {
		return err
	}

	config := stationWireGuard(private, addr, tun.ServerKey, tun.Endpoint, hub.Addr())
	if err := h.writeFile(wgPath, []byte(config), 0o600); err != nil {
		return err
	}

	return h.run("systemctl", "enable", "--now", "wg-quick@"+wgInterface)
}

// trustRegistry lets Docker check the registry the image comes from against the owner's CA:
// the registry on the VPS has a certificate from it, as the hub has.
func (h *Host) trustRegistry(image string) error {
	registry, _, ok := strings.Cut(image, "/")
	if !ok || !strings.ContainsAny(registry, ".:") {
		return nil // Docker Hub: the system's CAs
	}

	ca, err := os.ReadFile(h.path(caPath))
	if err != nil {
		return err
	}

	return h.writeFile(path.Join("/etc/docker/certs.d", registry, "ca.crt"), ca, 0o644)
}

// pullImage fetches the session image unless the host has it; without it the station runs
// but cannot start games, so a failure only warns.
func (h *Host) pullImage(image string) error {
	if h.check("docker", "image", "inspect", image) && !h.DryRun {
		return nil
	}

	if err := h.run("docker", "pull", image); err != nil {
		h.say("warning: the session image %s is not available (%v); games will not start until it is on this PC", image, err)
		return nil
	}

	h.dropOldImages(image)

	return nil
}

// dropOldImages removes the session images the station no longer runs: each update pulls a
// new one of 0.5–2.5 GB, and without this they pile up. Docker refuses an image a container
// still uses, and the station leaves it for the next update.
func (h *Host) dropOldImages(image string) {
	repo, _, ok := strings.Cut(image, "@")
	if !ok || h.DryRun {
		return
	}

	listing, err := h.output("docker", "images", "--digests", "--format", "{{.Repository}}@{{.Digest}} {{.ID}}", repo)
	if err != nil {
		return
	}

	for _, old := range oldImages(listing, image) {
		if err := h.run("docker", "image", "rm", old); err != nil {
			h.say("note: the old session image %s stays for now (%v)", old, err)
		}
	}
}

// oldImages picks out of a `docker images` listing ("repo@digest id" a line) the images other
// than the pinned one; a line of the pinned image's id is the same image under another name.
func oldImages(listing, image string) []string {
	type row struct{ ref, id string }

	var rows []row

	pinnedID := ""

	for line := range strings.SplitSeq(listing, "\n") {
		ref, id, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || strings.HasSuffix(ref, "@<none>") {
			continue
		}

		if ref == image {
			pinnedID = id
		}

		rows = append(rows, row{ref, id})
	}

	var old []string

	seen := map[string]bool{}

	for _, r := range rows {
		if r.ref == image || r.id == pinnedID || seen[r.ref] {
			continue
		}

		seen[r.ref] = true
		old = append(old, r.ref)
	}

	return old
}

// The UDP ports the players' devices reach the station on: the station's session.ice_port_min
// and ice_port_max, which the installed configuration leaves at their defaults.
const (
	icePortMin = 47000
	icePortMax = 47099
)

func firewallRule() []string {
	return []string{"allow", fmt.Sprintf("%d:%d/udp", icePortMin, icePortMax)}
}

// openFirewall lets the players' devices through ufw to the station's WebRTC ports: with
// incoming packets denied, a device on the same network never connects. Only ufw
// is known; with another firewall the owner of the PC opens the ports.
func (h *Host) openFirewall() {
	if !h.hasUfw() {
		return
	}

	if err := h.run("ufw", append(firewallRule(), "comment", "PixelCloud station")...); err != nil {
		h.say("warning: the firewall was not opened (%v); open UDP %d-%d for the players yourself", err, icePortMin, icePortMax)
	}
}

func (h *Host) closeFirewall() {
	if h.hasUfw() {
		_ = h.run("ufw", append([]string{"delete"}, firewallRule()...)...)
	}
}

func (h *Host) hasUfw() bool {
	if h.DryRun {
		return true
	}

	_, err := exec.LookPath("ufw")

	return err == nil
}

func (h *Host) startService() error {
	if err := h.run("systemctl", "daemon-reload"); err != nil {
		return err
	}

	if err := h.run("systemctl", "enable", "--now", serviceName); err != nil {
		return err
	}

	return h.run("systemctl", "enable", "--now", updateName+".timer")
}

// warnUnreadable names the game folders the station's user cannot read, e.g. inside a home
// directory closed to others.
func (h *Host) warnUnreadable(catalogs []string) {
	for _, dir := range catalogs {
		if !h.check("runuser", "-u", serviceUser, "--", "test", "-r", dir, "-a", "-x", dir) {
			h.say("warning: the station's user %q cannot read %s; let it, e.g. move the games to /srv/games or grant access: setfacl -R -m u:%s:rX %s",
				serviceUser, dir, serviceUser, dir)
		}
	}
}

func (h *Host) readState() (state, error) {
	data, err := os.ReadFile(h.path(statePath))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return state{}, errors.New("the station is not installed on this PC")
		}

		return state{}, err
	}

	var st state
	if err := json.Unmarshal(data, &st); err != nil {
		return state{}, fmt.Errorf("%s: %w", statePath, err)
	}

	return st, nil
}

// handshakeAge tells how long ago the tunnel last heard from the VPS.
func (h *Host) handshakeAge() string {
	out, err := h.output("wg", "show", wgInterface, "latest-handshakes")
	if err != nil {
		return ""
	}

	fields := strings.Fields(out)
	if len(fields) < 2 {
		return ""
	}

	at, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || at == 0 {
		return ", no handshake with the VPS yet"
	}

	return fmt.Sprintf(", last handshake %s ago", time.Since(time.Unix(at, 0)).Round(time.Second))
}

// defaultName is the station's name from the PC's host name, when it is a valid one.
func defaultName() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}

	name := strings.ToLower(host)
	if !trust.StationName.MatchString(name) {
		return ""
	}

	return name
}

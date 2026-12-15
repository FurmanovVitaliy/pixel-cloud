// Package overview builds VPS status commands and parses container and host metrics.
//
// Boundaries: pure command construction and stdout parsing; SSH execution lives in adapters/vps.
// Invariants: unknown or missing container sections produce "missing" state and Errors = -1.
// Errors: Parse returns an error only if the scanner fails on the input stream.
// Concurrency: stateless and safe for concurrent use.
package overview

import (
	"bufio"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrorLevel is a regex matching error/fatal/panic log lines in both Go and journalctl PCRE2.
const ErrorLevel = `(?i:level"?\s*[:=]\s*"?(?:error|fatal|panic))|\b(?:ERROR|FATAL|PANIC)\b`

// OutputMax bounds the overview command output read from the VPS.
const OutputMax = 1 << 20

// restartTimeout is what docker restart waits for a container to stop before killing it.
const restartTimeout = 20

var services = [...]string{"auth", "hub", "gateway", "caddy", "coturn", "postgres", "redis-auth", "redis-hub", "registry"}

// Services returns the VPS container service names in display order.
func Services() []string {
	out := make([]string, len(services))
	copy(out, services[:])

	return out
}

// HasService reports whether service is a known VPS container service.
func HasService(service string) bool {
	return slices.Contains(services[:], service)
}

// ContainerName returns the Docker container name for a service.
func ContainerName(service string) string { return "pixel-cloud-" + service + "-1" }

// Container is one service's container on the VPS.
type Container struct {
	Service string
	// State is docker's: running, restarting, exited…; "missing" when there is no container.
	State string
	// Status is docker's line, as "Up 47 minutes".
	Status string
	// Health is the health check's, empty without one.
	Health   string
	Image    string
	Version  string
	Started  time.Time
	Restarts int
	CPU      float64
	// CPUKnown is set when CPU is a percentage. A first cgroup reading has only CPUUse.
	CPUKnown bool
	// CPUUse is the container's cumulative CPU time, in microseconds.
	CPUUse   uint64
	Mem      uint64
	MemLimit uint64
	// Errors are the lines with an error level in the last hour; -1 when not counted.
	Errors int
}

// Running tells whether the container is running.
func (c Container) Running() bool { return c.State == "running" }

// Disk is one mounted filesystem.
type Disk struct {
	Target     string
	Size, Used uint64
}

// NetIface is an interface's bytes since the VPS started.
type NetIface struct {
	Name   string
	RX, TX uint64
}

// Host is the VPS as a whole.
type Host struct {
	Load       [3]float64
	CPUs       int
	MemTotal   uint64
	MemAvail   uint64
	Uptime     time.Duration
	Disks      []Disk
	Net        []NetIface
	CPUTotal   uint64
	CPUIdle    uint64
	DefaultNet string
}

// Overview is the VPS's services and host at one moment.
type Overview struct {
	Containers []Container
	Host       Host
	At         time.Time
}

// Command prints each part after a line "@@part"; a part that fails leaves its lines out.
func Command() string {
	inspect := `{"name":{{json .Name}},"restarts":{{.RestartCount}},"started":{{json .State.StartedAt}},` +
		`"image":{{json .Config.Image}},"state":{{json .State.Status}},` +
		`"health":{{if .State.Health}}{{json .State.Health.Status}}{{else}}""{{end}}}`

	var b strings.Builder

	b.WriteString("echo @@ps; docker ps -a --filter name=^pixel-cloud- --format '{{json .}}'\n")
	// cgroup counters, not docker stats: docker stats waits about two seconds for a CPU sample.
	// CPU percent is the difference between two of these readings.
	b.WriteString("echo @@stats; docker ps -a --filter name=^pixel-cloud- --no-trunc --format '{{.ID}} {{.Names}}' | while read -r id name; do " +
		"scope=/sys/fs/cgroup/system.slice/docker-$id.scope; " +
		"mem=$(awk '/^anon /{print $2; exit}' \"$scope/memory.stat\" 2>/dev/null); " +
		"[ -n \"$mem\" ] || mem=$(cat \"$scope/memory.current\" 2>/dev/null) || continue; " +
		"lim=$(cat \"$scope/memory.max\" 2>/dev/null || echo max); " +
		"cpu=$(awk '/^usage_usec /{print $2; exit}' \"$scope/cpu.stat\" 2>/dev/null || echo 0); " +
		"printf '%s %s %s %s\\n' \"$name\" \"$mem\" \"$lim\" \"$cpu\"; done\n")
	b.WriteString("echo @@inspect; ids=$(docker ps -aq --filter name=^pixel-cloud-); [ -n \"$ids\" ] && docker inspect --format '" + inspect + "' $ids\n")
	b.WriteString("echo @@load; cat /proc/loadavg; echo @@cpus; nproc; echo @@stat; head -1 /proc/stat\n")
	b.WriteString("echo @@mem; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo; echo @@uptime; cat /proc/uptime\n")
	b.WriteString("echo @@df; df -B1 --output=target,size,used /srv/pixel-cloud / | tail -n +2\n")
	b.WriteString("echo @@route; ip -o route show default; echo @@net; tail -n +3 /proc/net/dev\n")
	b.WriteString("echo @@errors; for s in " + strings.Join(services[:], " ") + "; do " +
		"printf '%s ' $s; journalctl CONTAINER_NAME=pixel-cloud-$s-1 --since -1h -o cat --no-pager --grep '" + ErrorLevel + "' 2>/dev/null | wc -l; done\n")

	return b.String()
}

// RestartCommand returns the docker restart command for service.
func RestartCommand(service string) (string, error) {
	if !HasService(service) {
		return "", fmt.Errorf("no service %q", service)
	}

	return fmt.Sprintf("docker restart -t %d %s", restartTimeout, ContainerName(service)), nil
}

// Parse parses the output of Command at timestamp at.
func Parse(out string, at time.Time) (Overview, error) {
	parts := map[string][]string{}
	part := ""

	scanner := bufio.NewScanner(strings.NewReader(out))
	scanner.Buffer(nil, OutputMax)

	for scanner.Scan() {
		line := scanner.Text()
		if name, ok := strings.CutPrefix(line, "@@"); ok {
			part = name
			continue
		}

		if strings.TrimSpace(line) != "" {
			parts[part] = append(parts[part], line)
		}
	}

	if err := scanner.Err(); err != nil {
		return Overview{}, err
	}

	return Overview{Containers: parseContainers(parts), Host: parseHost(parts), At: at}, nil
}

// ContainerCPU sets each container's CPU percent from the microseconds used since prev.
// The first reading has no prev, so the percent stays unknown. docker stats used to wait
// for its own sample; the cgroup counter is instant and the percent arrives on the next one.
func ContainerCPU(prev, cur *Overview) {
	if prev == nil || cur == nil {
		return
	}

	secs := cur.At.Sub(prev.At).Seconds()
	if secs <= 0 {
		return
	}

	used := make(map[string]uint64, len(prev.Containers))
	for i := range prev.Containers {
		used[prev.Containers[i].Service] = prev.Containers[i].CPUUse
	}

	for i := range cur.Containers {
		c := &cur.Containers[i]
		was, ok := used[c.Service]

		if !ok || c.CPUUse == 0 || c.CPUUse < was {
			continue
		}

		c.CPU = float64(c.CPUUse-was) / (secs * 1e6) * 100
		c.CPUKnown = true
	}
}

func parseContainers(parts map[string][]string) []Container {
	containers := make([]Container, len(services))
	byName := map[string]*Container{}

	for i, s := range services {
		containers[i] = Container{Service: s, State: "missing", Errors: -1}
		byName[ContainerName(s)] = &containers[i]
	}

	applyPS(parts["ps"], byName)
	applyInspect(parts["inspect"], byName)
	applyStats(parts["stats"], byName)

	countErrors(parts["errors"], byName)

	for i := range containers {
		containers[i].Version = imageVersion(containers[i].Image)
		if containers[i].Started.Year() <= 1 {
			containers[i].Started = time.Time{}
		}
	}

	return containers
}

// applyPS reads `docker ps` lines: each container's state, status and image.
func applyPS(lines []string, byName map[string]*Container) {
	var ps struct{ Names, Image, State, Status string }
	for _, line := range lines {
		if json.Unmarshal([]byte(line), &ps) == nil {
			if c := byName[ps.Names]; c != nil {
				c.State, c.Status, c.Image = ps.State, ps.Status, ps.Image
			}
		}
	}
}

// applyInspect reads `docker inspect` lines: restarts, health, image and start time.
func applyInspect(lines []string, byName map[string]*Container) {
	var in struct {
		Name, Started, Image, State, Health string
		Restarts                            int
	}
	for _, line := range lines {
		if json.Unmarshal([]byte(line), &in) == nil {
			if c := byName[strings.TrimPrefix(in.Name, "/")]; c != nil {
				c.Restarts, c.Health, c.Image = in.Restarts, in.Health, in.Image
				c.Started, _ = time.Parse(time.RFC3339Nano, in.Started)
			}
		}
	}
}

// statsLine is a `docker stats` line in JSON.
type statsLine struct {
	Name, CPUPerc, MemUsage, CPUUse string
}

// applyStats reads the stats lines: `docker stats` JSON, or the cgroup's
// "<name> <memory> <limit|max> <cpu usec>" when docker stats is not there.
func applyStats(lines []string, byName map[string]*Container) {
	var st statsLine
	for _, line := range lines {
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &st) == nil && st.Name != "" {
			applyDockerStats(&st, byName[st.Name])

			continue
		}

		applyCgroupStats(line, byName)
	}
}

func applyDockerStats(st *statsLine, c *Container) {
	if c == nil {
		return
	}

	if st.CPUPerc != "" {
		c.CPU, _ = strconv.ParseFloat(strings.TrimSuffix(st.CPUPerc, "%"), 64)
		c.CPUKnown = true
	}

	if st.CPUUse != "" {
		c.CPUUse, _ = strconv.ParseUint(st.CPUUse, 10, 64)
	}

	used, limit, _ := strings.Cut(st.MemUsage, "/")
	c.Mem, c.MemLimit = parseSize(used), parseSize(limit)
}

func applyCgroupStats(line string, byName map[string]*Container) {
	f := strings.Fields(line)
	if len(f) != 4 {
		return
	}

	c := byName[f[0]]
	if c == nil {
		return
	}

	c.Mem, _ = strconv.ParseUint(f[1], 10, 64)

	if f[2] != "max" {
		c.MemLimit, _ = strconv.ParseUint(f[2], 10, 64)
	}

	c.CPUUse, _ = strconv.ParseUint(f[3], 10, 64)
}

func countErrors(lines []string, byName map[string]*Container) {
	for _, line := range lines {
		if f := strings.Fields(line); len(f) == 2 {
			if c := byName[ContainerName(f[0])]; c != nil {
				c.Errors, _ = strconv.Atoi(f[1])
			}
		}
	}
}

func first(parts map[string][]string, part string) []string {
	if l := parts[part]; len(l) > 0 {
		return strings.Fields(l[0])
	}

	return nil
}

func parseHost(parts map[string][]string) Host {
	var h Host

	for i, f := range first(parts, "load") {
		if i < len(h.Load) {
			h.Load[i], _ = strconv.ParseFloat(f, 64)
		}
	}

	if f := first(parts, "cpus"); len(f) > 0 {
		h.CPUs, _ = strconv.Atoi(f[0])
	}

	h.CPUTotal, h.CPUIdle = parseCPU(first(parts, "stat"))
	h.MemTotal, h.MemAvail = parseMem(parts["mem"])

	if f := first(parts, "uptime"); len(f) > 0 {
		secs, _ := strconv.ParseFloat(f[0], 64)
		h.Uptime = time.Duration(secs) * time.Second
	}

	for _, line := range parts["df"] {
		if f := strings.Fields(line); len(f) == 3 {
			size, _ := strconv.ParseUint(f[1], 10, 64)
			used, _ := strconv.ParseUint(f[2], 10, 64)
			h.Disks = append(h.Disks, Disk{Target: f[0], Size: size, Used: used})
		}
	}

	if f := first(parts, "route"); len(f) > 0 {
		if i := slices.Index(f, "dev"); i >= 0 && i+1 < len(f) {
			h.DefaultNet = f[i+1]
		}
	}

	h.Net = parseNet(parts["net"], "wg0", h.DefaultNet)

	return h
}

func parseCPU(f []string) (total, idle uint64) {
	for i := 1; i < len(f); i++ {
		n, _ := strconv.ParseUint(f[i], 10, 64)
		total += n

		if i == 4 || i == 5 {
			idle += n
		}
	}

	return total, idle
}

func parseMem(lines []string) (total, avail uint64) {
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}

		kb, _ := strconv.ParseUint(f[1], 10, 64)

		switch f[0] {
		case "MemTotal:":
			total = kb << 10
		case "MemAvailable:":
			avail = kb << 10
		}
	}

	return total, avail
}

func parseNet(lines []string, names ...string) []NetIface {
	var out []NetIface

	for _, line := range lines {
		name, rest, _ := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		f := strings.Fields(rest)

		if !slices.Contains(names, name) || name == "" || len(f) < 9 {
			continue
		}

		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		out = append(out, NetIface{Name: name, RX: rx, TX: tx})
	}

	return out
}

func imageVersion(image string) string {
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[i+1:]
	}

	return image
}

var sizeUnits = map[string]float64{
	"B": 1, "kB": 1e3, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
	"KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40,
}

func parseSize(s string) uint64 {
	s = strings.TrimSpace(s)

	i := strings.IndexFunc(s, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i <= 0 {
		return 0
	}

	n, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0
	}

	return uint64(n * sizeUnits[strings.TrimSpace(s[i:])])
}

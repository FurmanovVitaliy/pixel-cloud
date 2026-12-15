package app

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
)

// sessionMemory is the memory a session may take: session.memory_limit when it is set, else three
// quarters of the station's memory, so a game cannot take the owner's PC whole. Empty when
// the station's memory is unknown: docker then sets no limit.
func sessionMemory(configured string) string {
	if configured != "" {
		return configured
	}

	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return ""
	}

	defer func() { _ = f.Close() }()

	return threeQuarters(f)
}

// threeQuarters is ¾ of MemTotal of a /proc/meminfo, in docker's "m" (MiB).
func threeQuarters(meminfo io.Reader) string {
	s := bufio.NewScanner(meminfo)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) < 2 || fields[0] != "MemTotal:" {
			continue
		}

		kib, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kib <= 0 {
			return ""
		}

		return strconv.FormatInt(kib*3/4/1024, 10) + "m"
	}

	return ""
}

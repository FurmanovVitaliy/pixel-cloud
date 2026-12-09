package overview

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleOut = `@@ps
{"Names":"pixel-cloud-hub-1","Image":"127.0.0.1:5000/pixel-cloud/hub:0123456789ab","State":"running","Status":"Up 47 minutes"}
{"Names":"pixel-cloud-postgres-1","Image":"postgres:17","State":"running","Status":"Up 2 weeks (healthy)"}
@@stats
{"Name":"pixel-cloud-hub-1","CPUPerc":"1.50%","MemUsage":"101MiB / 3.83GiB"}
@@inspect
{"name":"/pixel-cloud-hub-1","restarts":2,"started":"2025-01-02T03:04:05.123456789Z","image":"127.0.0.1:5000/pixel-cloud/hub:0123456789ab","state":"running","health":""}
{"name":"/pixel-cloud-postgres-1","restarts":0,"started":"2025-01-01T00:00:00.000000000Z","image":"postgres:17","state":"running","health":"healthy"}
@@load
0.08 0.19 0.15 1/317 2435312
@@cpus
2
@@stat
cpu  100 0 50 800 50 0 0 0 0 0
@@mem
MemTotal:        4015944 kB
MemAvailable:    3068636 kB
@@uptime
1613591.49 3155038.20
@@df
/srv/pixel-cloud 41940123648  5837328384
/                66264506368 44704301056
@@route
default via 203.0.113.1 dev eth0 onlink
@@net
    lo: 1 2 0 0 0 0 0 0 3 4 0 0 0 0 0 0
  eth0: 51010951984 40944853    0 7450    0     0          0         0 29898095681 29333294    0    0    0     0       0          0
   wg0: 40277822820 30893594 6281    0    0  6281          0         0 16324468912 21090667   32  285    0     0       0          0
@@errors
auth 0
hub 7
`

func TestParse(t *testing.T) {
	t.Parallel()

	o, err := Parse(sampleOut, time.Unix(0, 0))
	require.NoError(t, err)
	require.Len(t, o.Containers, len(Services()))

	by := map[string]Container{}
	for _, c := range o.Containers {
		by[c.Service] = c
	}

	hub := by["hub"]
	assert.True(t, hub.Running())
	assert.Equal(t, "0123456789ab", hub.Version)
	assert.Equal(t, 2, hub.Restarts)
	assert.InDelta(t, 1.5, hub.CPU, 0.001)
	assert.Equal(t, uint64(101<<20), hub.Mem)
	assert.Equal(t, 7, hub.Errors)
	assert.Equal(t, 2025, hub.Started.Year())

	assert.Equal(t, "17", by["postgres"].Version)
	assert.Equal(t, "healthy", by["postgres"].Health)
	assert.Equal(t, -1, by["postgres"].Errors)
	assert.Equal(t, "missing", by["registry"].State)

	assert.Contains(t, Command(), "@@ps")

	cmd, err := RestartCommand("hub")
	require.NoError(t, err)
	assert.Equal(t, "docker restart -t 20 pixel-cloud-hub-1", cmd)

	_, err = RestartCommand("unknown")
	require.Error(t, err)

	empty, err := Parse("", time.Unix(0, 0))
	require.NoError(t, err)
	assert.Empty(t, empty.Host.Disks)

	assert.Equal(t, []Disk(nil), parseHost(map[string][]string{"mem": {"bad"}}).Disks)
	assert.Equal(t, uint64(0), parseSize("bad"))
	assert.Equal(t, uint64(0), parseSize("1.2.3GiB"))
	assert.Equal(t, "busybox", imageVersion("busybox"))

	_, err = Parse("@@ps\n"+string(make([]byte, OutputMax+1)), time.Unix(0, 0))
	require.Error(t, err)
}

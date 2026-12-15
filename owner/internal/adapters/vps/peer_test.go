package vps

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/configedit"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/logs"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPeerAddAndRemove_Local(t *testing.T) {
	t.Parallel()

	conf := filepath.Join(t.TempDir(), "wg0.conf")
	k := publicKey(t)
	require.NoError(t, os.WriteFile(conf, []byte(remoteConf(t)), 0o600))

	var ran []string

	run := func(name string, args ...string) error {
		ran = append(ran, name)
		return nil
	}

	peerData := vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: k})
	p, err := PeerAdd(conf, peerData, run)
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", p.Name)
	require.NoError(t, PeerRemove(conf, "alice-pc", run))
	assert.Len(t, ran, 2)

	// Validation and failure branches
	_, err = PeerAdd(conf, []byte("bad"), run)
	require.Error(t, err)
	_, err = PeerAdd(filepath.Join(t.TempDir(), "missing.conf"), peerData, run)
	require.Error(t, err)
	_, err = PeerAdd(conf, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.2", WireGuard: k}), run)
	require.Error(t, err)

	failRun := func(string, ...string) error { return errors.New("wg failed") }
	_, err = PeerAdd(conf, peerData, failRun)
	require.ErrorIs(t, err, ErrNotLive)
	require.ErrorIs(t, PeerRemove(conf, "alice-pc", failRun), ErrNotLive)

	require.Error(t, PeerRemove(filepath.Join(t.TempDir(), "missing.conf"), "alice-pc", run))
	require.Error(t, PeerRemove(conf, "missing", run))

	roConf := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(roConf, []byte(remoteConf(t)), 0o400))
	_, err = PeerAdd(roConf, peerData, run)
	require.Error(t, err)

	roConf2 := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(roConf2, []byte(remoteConf(t)+"\n# pixel-cloud station: alice-pc\n[Peer]\nPublicKey = "+k+"\nAllowedIPs = 10.0.0.3/32\n"), 0o400))
	require.Error(t, PeerRemove(roConf2, "alice-pc", run))
}

func TestServicesOverviewAndErrors(t *testing.T) {
	t.Parallel()

	fake := &fakeSSH{
		Answers: map[string]string{overview.Command(): "@@ps\n"},
		Fail:    map[string]error{"journalctl CONTAINER_NAME=pixel-cloud-hub-1 -o json --output-fields=__REALTIME_TIMESTAMP,MESSAGE --no-pager -n 100": errors.New("ssh failed")},
	}

	o, err := ServicesOverview(context.Background(), fake)
	require.NoError(t, err)
	assert.Len(t, o.Containers, len(overview.Services()))

	_, err = ServicesOverview(context.Background(), &fakeSSH{Fail: map[string]error{overview.Command(): errors.New("ssh failed")}})
	require.Error(t, err)

	_, err = Logs(context.Background(), fake, logs.Query{Service: "hub", Lines: 100})
	require.Error(t, err)

	_, err = ReadConfig(context.Background(), fake, "postgres")
	require.Error(t, err)
	_, err = RemotePeerAdd(context.Background(), fake, []byte("bad"))
	require.Error(t, err)
	_, err = RemotePeerAdd(context.Background(), &fakeSSH{Fail: map[string]error{readWireGuard: errors.New("ssh")}}, vpsPeerFileOf(t, wireguard.Peer{Name: "a", Address: "10.0.0.3", WireGuard: publicKey(t)}))
	require.Error(t, err)
	require.Error(t, RemotePeerRemove(context.Background(), &fakeSSH{Fail: map[string]error{readWireGuard: errors.New("ssh")}}, "a"))

	// RemotePeerRemove when peer block has no PublicKey
	noPubConf := remoteConf(t) + "\n# pixel-cloud station: nopub\n[Peer]\nAllowedIPs = 10.0.0.4/32\n"
	fakeNoPub := &fakeSSH{Answers: map[string]string{readWireGuard: noPubConf}}
	require.NoError(t, RemotePeerRemove(context.Background(), fakeNoPub, "nopub"))
	assert.Equal(t, "true", fakeNoPub.Commands[2])

	// VolumeState SSH error
	_, err = VolumeState(context.Background(), &fakeSSH{Fail: map[string]error{volumeStateCmd: errors.New("ssh")}})
	require.Error(t, err)

	// WriteConfig SSH write error
	sum := configedit.SHA256Hex("mode: steam\n")
	writeCmd := configedit.WriteInPlaceCommand("/srv/pixel-cloud/config/hub.yaml", sum, configedit.SHA256Hex("mode: circle\n"))
	fakeWC := &fakeSSH{
		Answers: map[string]string{"cat '/srv/pixel-cloud/config/hub.yaml'": "mode: steam\n"},
		Fail:    map[string]error{writeCmd: errors.New("ssh")},
	}
	_, err = WriteConfig(context.Background(), fakeWC, "hub", sum, "mode: circle\n")
	require.Error(t, err)
}

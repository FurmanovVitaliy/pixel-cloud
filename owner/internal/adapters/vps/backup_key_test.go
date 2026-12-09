package vps

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallBackupKey_Once(t *testing.T) {
	t.Parallel()

	line := `restrict,command="/usr/local/sbin/pixel-cloud-backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup`
	fake := &fakeSSH{Answers: map[string]string{hasAuthorizedKey: "present\n"}}
	require.NoError(t, InstallBackupKey(context.Background(), fake, line))
	assert.Equal(t, []string{hasAuthorizedKey}, fake.Commands)
	assert.Equal(t, line+"\n", string(fake.Stdin[hasAuthorizedKey]))

	fake = &fakeSSH{Answers: map[string]string{hasAuthorizedKey: "absent\n"}}
	require.NoError(t, InstallBackupKey(context.Background(), fake, line))
	assert.Equal(t, []string{hasAuthorizedKey, addAuthorizedKey}, fake.Commands)
	assert.Equal(t, line+"\n", string(fake.Stdin[addAuthorizedKey]))

	fake = &fakeSSH{Answers: map[string]string{hasAuthorizedKey: "maybe\n"}}
	require.Error(t, InstallBackupKey(context.Background(), fake, line))
	assert.Error(t, InstallBackupKey(context.Background(), fake, line+"\nssh-ed25519 AAAA other"), "one line only")
}

func TestInstallBackupKey_BoundsTheAnswer(t *testing.T) {
	t.Parallel()

	line := `restrict,command="/usr/local/sbin/pixel-cloud-backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup`
	fake := &fakeSSH{Answers: map[string]string{hasAuthorizedKey: strings.Repeat("present\n", 1<<17)}}
	require.ErrorContains(t, InstallBackupKey(context.Background(), fake, line), "more than")
}

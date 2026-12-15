package vps

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The passphrase goes to cryptsetup byte for byte: a newline added would be part of the key.
func TestUnlock_SendsThePassphraseExactly(t *testing.T) {
	t.Parallel()

	fake := &fakeSSH{Answers: map[string]string{unlockVolumeCmd: "NAME   STATUS\nauth   running\n"}}

	var out bytes.Buffer
	require.NoError(t, Unlock(context.Background(), fake, []byte("pässwörd "), &out))
	assert.Equal(t, []string{"pixel-cloud-unlock --stdin"}, fake.Commands)
	assert.Equal(t, []byte("pässwörd "), fake.Stdin[unlockVolumeCmd])
	assert.Contains(t, out.String(), "auth   running")

	assert.Error(t, Unlock(context.Background(), fake, nil, &out), "an empty passphrase is not sent")
}

func TestVolumeState_OnlyExactAnswers(t *testing.T) {
	t.Parallel()

	for answer, locked := range map[string]bool{"locked\n": true, "unlocked\n": false} {
		got, err := VolumeState(context.Background(), &fakeSSH{Answers: map[string]string{volumeStateCmd: answer}})
		require.NoError(t, err, answer)
		assert.Equal(t, locked, got, answer)
	}

	for _, answer := range []string{"locked", "unlocked\nx", "", "LOCKED\n"} {
		_, err := VolumeState(context.Background(), &fakeSSH{Answers: map[string]string{volumeStateCmd: answer}})
		assert.Error(t, err, "%q", answer)
	}
}

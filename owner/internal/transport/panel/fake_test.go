package panel

import (
	"context"
	"fmt"
	"io"
)

type fakeSSH struct {
	Answers  map[string]string
	Stderr   map[string]string
	Fail     map[string]error
	Commands []string
	Stdin    map[string][]byte
}

func (f *fakeSSH) Run(_ context.Context, command string, stdin io.Reader, stdout, stderr io.Writer) error {
	f.Commands = append(f.Commands, command)

	if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return err
		}

		if f.Stdin == nil {
			f.Stdin = map[string][]byte{}
		}

		f.Stdin[command] = data
	}

	if msg, ok := f.Stderr[command]; ok && stderr != nil {
		_, _ = fmt.Fprint(stderr, msg)
	}

	if err, ok := f.Fail[command]; ok {
		return err
	}

	if stdout != nil {
		_, _ = fmt.Fprint(stdout, f.Answers[command])
	}

	return nil
}

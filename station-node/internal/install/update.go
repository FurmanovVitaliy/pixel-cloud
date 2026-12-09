package install

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

// stationPublicKey is this PC's WireGuard public key, which the owner knows the station by.
func (h *Host) stationPublicKey() (string, error) {
	private, err := readSecretText(h.path(wgKeyPath))
	if err != nil {
		return "", fmt.Errorf("this PC has no station key: install first (%w)", err)
	}

	return publicKeyOf(private)
}

// installedOwnerKey is the owner key the station was installed with.
func (h *Host) installedOwnerKey() (ed25519.PublicKey, error) {
	data, err := os.ReadFile(h.path(ownerPubPath))
	if err != nil {
		return nil, fmt.Errorf("the owner key of the installation: %w", err)
	}

	return trust.ParsePublicKey(string(data))
}

var imageLine = regexp.MustCompile(`(?m)^(\s+image:\s*).*$`)

// setImage points the installed config and state at a new session image.
func (h *Host) setImage(st state) error {
	config, err := os.ReadFile(h.path(configPath))
	if err != nil {
		return err
	}

	if !imageLine.Match(config) {
		return errors.New("the installed config names no session image")
	}

	config = imageLine.ReplaceAll(config, []byte("${1}"+strconv.Quote(st.Image)))
	if writeFileErr := h.writeFile(configPath, config, 0o644); writeFileErr != nil {
		return writeFileErr
	}

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}

	return h.writeFile(statePath, data, 0o644)
}

func readSecretText(path string) (string, error) {
	//nolint:gosec // G304: the path is the operator's command-line argument or the station's own file
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

// The files publish.sh puts on the site for self-update.
const (
	siteBinary = "/download/pixel-cloud-station"
	siteImage  = "/download/session-image"
)

// SelfUpdate takes the owner's new version from the site, run hourly by a timer as root: a
// new binary only with the signature of the key the station was installed with, which the
// new binary then installs itself with update; a new session image pinned by digest. A
// session in play postpones it to the next run: a restart would end the game.
func SelfUpdate(host *Host, args []string) error { //nolint:gocyclo // the steps of an update in order
	flags := flag.NewFlagSet("self-update", flag.ContinueOnError)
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

	if st.Site == "" {
		return errors.New("the installation names no site: install again with -code")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	sig, err := host.fetch(ctx, st.Site+siteBinary+".sig", 1<<10)
	if err != nil {
		return err
	}

	have, _ := os.ReadFile(host.path(binaryPath + ".sig"))
	newBinary := strings.TrimSpace(string(sig)) != strings.TrimSpace(string(have))

	image, err := host.fetch(ctx, st.Site+siteImage, 1<<10)
	if err != nil {
		return err
	}

	newImage := strings.TrimSpace(string(image)) != st.Image
	if newImage {
		// The image digest is only as trustworthy as its owner signature: the VPS serves it and
		// could name a hostile image. Verify the signature with the key the station was
		// installed with before pinning or pulling.
		imageSig, sigErr := host.fetch(ctx, st.Site+siteImage+".sig", 1<<10)
		if sigErr != nil {
			return sigErr
		}

		owner, ownerErr := host.installedOwnerKey()
		if ownerErr != nil {
			return ownerErr
		}

		if verifyErr := trust.VerifySignature(image, string(imageSig), owner); verifyErr != nil {
			return fmt.Errorf("the site's session image: %w", verifyErr)
		}

		if err := trust.CheckPinned(strings.TrimSpace(string(image))); err != nil {
			return fmt.Errorf("the site's session image: %w", err)
		}
	}

	if !newBinary && !newImage {
		return nil
	}

	if host.playing() {
		host.say("a game is in play: the update waits for the next run")
		return nil
	}

	if newImage {
		st.Image = strings.TrimSpace(string(image))
		if err := host.setImage(st); err != nil {
			return err
		}

		host.say("session image: %s", st.Image)
	}

	if newBinary {
		return host.updateFrom(ctx, st.Site, sig)
	}

	return firstError(
		func() error { return host.trustRegistry(st.Image) },
		func() error { return host.pullImage(st.Image) },
		func() error { return host.run("systemctl", "restart", serviceName) },
	)
}

// updateFrom downloads the site's binary next to the installed one, checks the owner's
// signature and lets the new binary install itself.
func (h *Host) updateFrom(ctx context.Context, site string, sig []byte) error {
	data, err := h.fetch(ctx, site+siteBinary, 512<<20)
	if err != nil {
		return err
	}

	next := binaryPath + ".next"
	if writeErr := h.writeFile(next, data, 0o755); writeErr != nil {
		return writeErr
	}
	defer func() { _ = os.Remove(h.path(next)); _ = os.Remove(h.path(next + ".sig")) }()

	if writeErr := h.writeFile(next+".sig", sig, 0o644); writeErr != nil {
		return writeErr
	}

	owner, err := h.installedOwnerKey()
	if err != nil {
		return err
	}

	if err := trust.VerifyFile(h.path(next), owner); err != nil {
		return fmt.Errorf("the site's binary is not the owner's: %w", err)
	}

	host := h.path(next)
	if h.DryRun {
		h.say("[dry-run] %s update", host)
		return nil
	}

	h.say("new station version: installing")

	return h.run(host, "update")
}

// fetch reads a file from the site, at most limit bytes.
func (h *Host) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}

	res, err := h.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than expected", url)
	}

	return data, nil
}

// playing tells whether a game session runs: its container is named after the session.
func (h *Host) playing() bool {
	if h.DryRun {
		return false
	}

	out, err := exec.CommandContext(context.Background(), "docker", "ps", "-q", "--filter", "name=^pixel-cloud-session-").Output()
	// Unsure, it does not restart.
	return err != nil || strings.TrimSpace(string(out)) != ""
}

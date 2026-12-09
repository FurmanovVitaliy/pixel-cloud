// Package app runs the pixel-cloud-owner web panel lifecycle: HTTP listener, opener unix socket,
// browser launch, and graceful shutdown.
//
// Boundaries: wires adapters (ownerdir, systemd) with transport/panel; CLI parsing lives in cmd/pixel-cloud-owner.
// Invariants: listens only on loopback (127.0.0.1); closes cached admin connections on exit.
// Errors: returns listener, socket, panel initialization, or server shutdown errors.
// Concurrency: runs opener socket and HTTP server goroutines until SIGINT/SIGTERM or server error.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/systemd"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/transport/panel"
)

// ServePanel parses panel flags and serves the panel on loopback until interrupted.
func ServePanel(args []string) error { //nolint:gocyclo // wiring listener, opener socket, browser launch, and graceful shutdown
	fs := flag.NewFlagSet("pixel-cloud-owner", flag.ContinueOnError)
	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	noOpen := fs.Bool("no-open", false, "print the panel's link without opening a browser")

	listen := fs.String("listen", "", "a fixed loopback address, as the service listens; a login link comes from pixel-cloud-owner open")
	if err := fs.Parse(args); err != nil {
		return err
	}

	address := "127.0.0.1:0"

	if *listen != "" {
		host, _, err := net.SplitHostPort(*listen)
		if err != nil || host != "127.0.0.1" {
			return errors.New("-listen: 127.0.0.1:<port>, the panel stays on loopback")
		}

		address = *listen
	}

	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", address)
	if err != nil {
		return err
	}

	host := ln.Addr().String()

	p, loginPath, err := panel.New(ownerdir.Open(*dir), host)
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer p.Close()

	if *listen != "" {
		sock, err := systemd.OpenerSocket()
		if err != nil {
			_ = ln.Close()
			return err
		}

		opener, err := panel.ListenOpener(sock)
		if err != nil {
			_ = ln.Close()
			return err
		}
		defer func() { _ = opener.Close() }()

		go func() {
			if err := p.ServeOpener(opener); err != nil {
				fmt.Fprintln(os.Stderr, "the opener socket:", err)
			}
		}()
	}

	link := "http://" + host + loginPath

	if *listen != "" {
		fmt.Printf("the panel runs at http://%s: pixel-cloud-owner open logs in\n", host)
	} else {
		fmt.Printf("the panel, for this browser only, once: %s\n", link)
	}

	if !*noOpen {
		if err := exec.CommandContext(context.Background(), "xdg-open", link).Start(); err != nil { //nolint:gosec // internal command and args, not user-controlled
			fmt.Printf("open the link yourself: %v\n", err)
		}
	}

	server := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdown); err != nil {
		return err
	}

	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

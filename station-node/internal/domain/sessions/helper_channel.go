package sessions

import (
	"bufio"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// helperWriteTimeout bounds handing one line to a helper.
const helperWriteTimeout = time.Second

// helperChannel is a socket of the station that a helper in the session's container connects
// to; the last connection is the helper. The station listens and the helper connects: the
// station never connects to a path the game could have replaced with a link to another socket
// of the host.
type helperChannel struct {
	ln *net.UnixListener
	// onConnect, if set, is called after each connection of the helper, outside mu.
	onConnect func(*helperChannel)
	// onLine, if set, gets each line the helper sends back, without its newline.
	onLine func(line string)
	mu     sync.Mutex
	conn   net.Conn
}

// listenHelper binds the socket in the session's socket directory, readable and writable by
// its group, the game's.
func listenHelper(dir, name string, onConnect func(*helperChannel)) (*helperChannel, error) {
	return listenHelperLines(dir, name, onConnect, nil)
}

// listenHelperLines is listenHelper whose helper also sends lines back, each to onLine.
func listenHelperLines(dir, name string, onConnect func(*helperChannel), onLine func(string)) (*helperChannel, error) {
	path := filepath.Join(dir, name)

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}

	//nolint:gosec // G302: the socket is shared with the game user's group
	if err := os.Chmod(path, 0o660); err != nil { //coverage:ignore the socket just bound, removed before its mode is set
		_ = ln.Close()
		return nil, err
	}

	c := &helperChannel{ln: ln, onConnect: onConnect, onLine: onLine}
	go c.accept()

	return c, nil
}

func (c *helperChannel) accept() {
	for {
		conn, err := c.ln.Accept()
		if err != nil {
			return // closed
		}

		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}

		c.conn = conn
		c.mu.Unlock()

		if c.onLine != nil {
			go c.read(conn)
		}

		if c.onConnect != nil {
			c.onConnect(c)
		}
	}
}

// maxHelperLine bounds a line from the helper: the container is not trusted.
const maxHelperLine = 256

// read hands the helper's lines to onLine until the connection goes; a line too long ends it.
func (c *helperChannel) read(conn net.Conn) {
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, maxHelperLine), maxHelperLine)

	for scanner.Scan() {
		c.onLine(scanner.Text())
	}
}

// send hands one line to the helper.
func (c *helperChannel) send(line string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return errNoHelper
	}

	if err := c.conn.SetWriteDeadline(time.Now().Add(helperWriteTimeout)); err != nil {
		return err
	}

	_, err := c.conn.Write([]byte(line + "\n"))

	return err
}

// micWriteTimeout bounds a packet of the microphone: a helper that does not read loses it, as
// the network would.
const micWriteTimeout = 20 * time.Millisecond

// sendFrame hands one packet to the helper, its length first (2 bytes, big endian); a packet that
// does not go at once is dropped.
func (c *helperChannel) sendFrame(packet []byte) error {
	if len(packet) > 0xffff {
		return errBadFrame
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return errNoHelper
	}

	if err := c.conn.SetWriteDeadline(time.Now().Add(micWriteTimeout)); err != nil {
		return err
	}

	frame := make([]byte, 2+len(packet))
	binary.BigEndian.PutUint16(frame, uint16(len(packet))) //nolint:gosec // G115: bounded above
	copy(frame[2:], packet)

	_, err := c.conn.Write(frame)

	return err
}

var errBadFrame = errors.New("a packet too large for a frame")

func (c *helperChannel) close() {
	if c == nil {
		return
	}

	_ = c.ln.Close()
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		_ = c.conn.Close()
	}
}

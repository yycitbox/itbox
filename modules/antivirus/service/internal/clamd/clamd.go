// Package clamd talks to the ClamAV daemon over its TCP protocol.
package clamd

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("the scanner engine is not answering")
	ErrRejected    = errors.New("the scanner engine refused this input")
)

type Version struct {
	Engine      string
	Definitions time.Time
}

// Engine is all the service asks of a scanner, so another can replace ClamAV.
type Engine interface {
	Scan(ctx context.Context, r io.Reader) (threat string, err error) // "" = clean
	Version(ctx context.Context) (Version, error)
}

const (
	dialTimeout = 2 * time.Second
	scanTimeout = 2 * time.Minute
	chunk       = 64 << 10
)

type client struct{ addr string }

// New is the engine listening at addr.
func New(addr string) Engine { return client{addr} }

// dial opens one connection that gives up with ctx; each command uses its own.
func (c client) dial(ctx context.Context) (net.Conn, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "tcp", c.addr)
	if err != nil {
		cancel()
		return nil, nil, unavailable(err)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	return conn, func() { stop(); cancel(); conn.Close() }, nil
}

func unavailable(err error) error { return fmt.Errorf("%w: %v", ErrUnavailable, err) }

func reply(conn net.Conn) (string, error) {
	s, err := bufio.NewReader(io.LimitReader(conn, 4096)).ReadString(0)
	if err != nil {
		return "", unavailable(err)
	}
	return strings.TrimSuffix(s, "\x00"), nil
}

func (c client) Scan(ctx context.Context, r io.Reader) (string, error) {
	conn, done, err := c.dial(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	if _, err := io.WriteString(conn, "zINSTREAM\x00"); err != nil {
		return "", unavailable(err)
	}
	buf := make([]byte, 4+chunk)
	var sendErr error
	for sendErr == nil {
		n, err := r.Read(buf[4:])
		if n > 0 {
			binary.BigEndian.PutUint32(buf, uint32(n))
			_, sendErr = conn.Write(buf[:4+n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read the file: %w", err)
		}
	}
	if sendErr == nil {
		_, sendErr = conn.Write([]byte{0, 0, 0, 0})
	}
	// An engine that refuses the input answers and hangs up while we are
	// still sending, so read its answer even after a failed write.
	answer, err := reply(conn)
	if err != nil {
		if sendErr != nil {
			return "", unavailable(sendErr)
		}
		return "", err
	}
	switch {
	case strings.HasSuffix(answer, " FOUND"):
		return strings.TrimSuffix(strings.TrimPrefix(answer, "stream: "), " FOUND"), nil
	case strings.HasSuffix(answer, "ERROR"):
		return "", fmt.Errorf("%w: %s", ErrRejected, answer)
	case answer == "stream: OK" && sendErr == nil:
		return "", nil
	}
	return "", unavailable(fmt.Errorf("unexpected answer %q", answer))
}

func (c client) Version(ctx context.Context) (Version, error) {
	conn, done, err := c.dial(ctx)
	if err != nil {
		return Version{}, err
	}
	defer done()
	if _, err := io.WriteString(conn, "zVERSION\x00"); err != nil {
		return Version{}, unavailable(err)
	}
	answer, err := reply(conn)
	if err != nil {
		return Version{}, err
	}
	// "ClamAV 1.5.5/27700/Fri Jan  1 08:00:00 2027"; without definitions only
	// the first part is there.
	parts := strings.Split(answer, "/")
	v := Version{Engine: strings.TrimPrefix(parts[0], "ClamAV ")}
	if len(parts) == 3 {
		v.Definitions, _ = time.Parse(time.ANSIC, parts[2])
	}
	return v, nil
}

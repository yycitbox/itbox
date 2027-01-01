package clamd

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

// Fake is a stand-in engine for tests. It calls anything holding "TEST-VIRUS"
// infected and refuses anything holding "TEST-REJECT", so no real malware test
// string has to live in the repository.
func Fake(t testing.TB) (addr string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serveFake(conn)
		}
	}()
	return l.Addr().String()
}

func serveFake(conn net.Conn) {
	defer conn.Close()
	var cmd []byte
	one := make([]byte, 1)
	for {
		if _, err := io.ReadFull(conn, one); err != nil {
			return
		}
		if one[0] == 0 {
			break
		}
		cmd = append(cmd, one[0])
	}
	answer := "ClamAV 1.5.5/27700/Fri Jan  1 08:00:00 2027"
	if string(cmd) == "zINSTREAM" {
		var body bytes.Buffer
		var size [4]byte
		for {
			if _, err := io.ReadFull(conn, size[:]); err != nil {
				return
			}
			n := binary.BigEndian.Uint32(size[:])
			if n == 0 {
				break
			}
			if _, err := io.CopyN(&body, conn, int64(n)); err != nil {
				return
			}
		}
		switch {
		case bytes.Contains(body.Bytes(), []byte("TEST-VIRUS")):
			answer = "stream: Test.Virus FOUND"
		case bytes.Contains(body.Bytes(), []byte("TEST-REJECT")):
			answer = "INSTREAM size limit exceeded. ERROR"
		default:
			answer = "stream: OK"
		}
	}
	io.WriteString(conn, answer+"\x00")
}

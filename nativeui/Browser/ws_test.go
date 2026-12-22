package Browser

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"testing"
)

// Minimal server: handshake, read one masked text frame (checking
// the unmasked payload is "hello"), reply with a 70k message split
// into two fragments with a ping between them, then read the pong.
func TestWSRoundTrip(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	errCh := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		for {
			line, _ := r.ReadString('\n')
			if line == "\r\n" {
				break
			}
			if strings.HasPrefix(line, "Sec-WebSocket-Key:") {
				key := strings.TrimSpace(line[len("Sec-WebSocket-Key:"):])
				sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
				fmt.Fprintf(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
			}
		}
		readFrame := func() (byte, []byte, error) {
			hdr := make([]byte, 2)
			if _, err := r.Read(hdr); err != nil {
				return 0, nil, err
			}
			if hdr[1]&0x80 == 0 {
				return 0, nil, fmt.Errorf("client frame not masked")
			}
			n := uint64(hdr[1] & 0x7f)
			if n == 126 {
				var b [2]byte
				if _, err := r.Read(b[:]); err != nil {
					return 0, nil, err
				}
				n = uint64(binary.BigEndian.Uint16(b[:]))
			}
			mask := make([]byte, 4)
			if _, err := r.Read(mask); err != nil {
				return 0, nil, err
			}
			payload := make([]byte, n)
			if _, err := r.Read(payload); err != nil {
				return 0, nil, err
			}
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
			return hdr[0] & 0x0f, payload, nil
		}
		if _, payload, err := readFrame(); err != nil {
			errCh <- err
			return
		} else if string(payload) != "hello" {
			errCh <- fmt.Errorf("unmasked payload %q, want hello", payload)
			return
		}
		send := func(fin bool, op byte, data []byte) {
			finByte := byte(0)
			if fin {
				finByte = 0x80
			}
			h := []byte{op | finByte, 126}
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], uint16(len(data)))
			h = append(h, b[:]...)
			c.Write(append(h, data...))
		}
		send(false, 1, make([]byte, 40000))
		c.Write([]byte{0x89, 0x03, 'p', 'i', 'n'})
		if op, payload, err := readFrame(); err != nil {
			errCh <- err
		} else if op != 10 || string(payload) != "pin" {
			errCh <- fmt.Errorf("pong op %d payload %q", op, payload)
		}
		send(true, 0, make([]byte, 30000))
		errCh <- nil
	}()
	c, err := wsDial("ws://" + ln.Addr().String() + "/session")
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err := c.writeText([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	msg, err := c.readMessage()
	if err != nil {
		t.Fatal(err)
	}
	if len(msg) != 70000 {
		t.Fatalf("got %d bytes, want 70000", len(msg))
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

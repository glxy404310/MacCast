package main

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

const mediaPro = "maccast/5"
const mediaFast = "maccast/4"
const mediaProtocol = "maccast/3"
const maxFrame = 8 << 20
const maxAudio = 65536

// Isolate media backpressure from the control channel. No screen or sound is recorded.
func packet(t byte, data []byte) []byte {
	b := make([]byte, len(data)+5)
	b[0] = t
	binary.LittleEndian.PutUint32(b[1:], uint32(len(data)))
	copy(b[5:], data)
	return b
}
func validSize(t byte, n uint32) bool {
	return (t == 'T' && n == 10) || ((t == 'V' || t == 'H' || t == 'X') && n > 0 && n <= maxFrame) || (t == 'A' && n >= 4 && n <= maxAudio && n%4 == 0) || (t == 'P' && n == 0)
}
func mirrorClient(cert tls.Certificate, host, pin string) (*tls.Conn, error) {
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{mediaPro, mediaFast, mediaProtocol},
		InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
			if pin == "" || fingerprint(st) != pin || (st.NegotiatedProtocol != mediaProtocol && st.NegotiatedProtocol != mediaFast && st.NegotiatedProtocol != mediaPro) {
				return fmt.Errorf("请更新 Windows 并检查配对")
			}
			return nil
		}}
	c, err := tls.DialWithDialer(&net.Dialer{Timeout: 4 * time.Second}, "tcp4", net.JoinHostPort(host, port), cfg)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var ack [3]byte
	if _, e := io.ReadFull(c, ack[:]); e != nil || string(ack[:]) != "MC3" {
		c.Close()
		return nil, fmt.Errorf("请检查 Windows 控制连接")
	}
	c.SetDeadline(time.Time{})
	return c, nil
}
// The paired receiver must not expire its independent media and control
// reads before the sender finishes a lid transition. EOF still ends both
// reads immediately. Only the extended-display T flag enables this budget.
const extendedReadTimeout = lidTransition + 2*time.Second

func relay(c *tls.Conn, w io.Writer, extended func()) {
	defer c.Close()
	if _, err := c.Write([]byte("MC3")); err != nil {
		return
	}
	var head [5]byte
	defer w.Write(packet('E', nil))
	timeout := 10 * time.Second
	for {
		c.SetReadDeadline(time.Now().Add(timeout))
		if _, e := io.ReadFull(c, head[:]); e != nil {
			return
		}
		n := binary.LittleEndian.Uint32(head[1:])
		if !validSize(head[0], n) || ((head[0] == 'T' || head[0] == 'X') && c.ConnectionState().NegotiatedProtocol != mediaPro) {
			return
		}
		if head[0] == 'P' {
			continue
		}
		data := make([]byte, int(n)+5)
		copy(data, head[:])
		if _, e := io.ReadFull(c, data[5:]); e != nil {
			return
		}
		if head[0] == 'T' && data[5+9] == 1 && timeout != extendedReadTimeout {
			timeout = extendedReadTimeout
			extended()
		}
		if _, e := w.Write(data); e != nil {
			return
		}
	}
}

// Convert length-prefixed AVC NAL units to Annex B in place.
func annexUnits(data []byte) (bool, bool) { return convertAnnex(data, false) }
func convertAnnex(data []byte, hevc bool) (idr, valid bool) {
	if len(data) == 0 {
		return false, false
	}
	for len(data) > 0 {
		if len(data) < 5 {
			return false, false
		}
		n := int(binary.BigEndian.Uint32(data))
		if n < 1 || n > len(data)-4 {
			return false, false
		}
		unit := (data[4] >> 1) & 63
		if hevc && n < 2 {
			return false, false
		}
		if (hevc && unit >= 16 && unit <= 23) || (!hevc && data[4]&31 == 5) {
			idr = true
		}
		binary.BigEndian.PutUint32(data, 1)
		data = data[4+n:]
	}
	return idr, true
}

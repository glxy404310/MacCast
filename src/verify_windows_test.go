package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirectWindow(t *testing.T) {
	t.Run("JPEG", func(t *testing.T) { testStream(t, false, false) })
	t.Run("H264", func(t *testing.T) { testStream(t, true, false) })
	t.Run("HEVC", func(t *testing.T) { testStream(t, true, true) })
}
func testStream(t *testing.T, fast, hevc bool) {
	if os.Getenv("MC_TEST_GUI") != "1" {
		t.Skip("optional WinForms integration test")
	}
	root, err := filepath.Abs("../qa03")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", t.TempDir())
	client := setup()
	cleaf, _ := x509.ParseCertificate(client.Certificate[0])
	ca := fmt.Sprintf("%x", sha256.Sum256(cleaf.RawSubjectPublicKeyInfo))
	t.Setenv("APPDATA", t.TempDir())
	server := setup()
	sleaf, _ := x509.ParseCertificate(server.Certificate[0])
	pin := fmt.Sprintf("%x", sha256.Sum256(sleaf.RawSubjectPublicKeyInfo))
	if err := save("trusted", ca); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(root, "Check.exe"))
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	time.Sleep(time.Second)
	if c, e := mirrorClient(client, "127.0.0.1", pin); e == nil {
		c.Close()
		t.Fatal("accepted without control channel")
	}
	c, err := tls.Dial("tcp4", net.JoinHostPort("127.0.0.1", port), &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{client}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := lineReader(c)
	if !r.Scan() || r.Text() != "OK" {
		t.Fatal("control rejected")
	}
	send(c, "input_v4")
	// H.264 exercises native cursor negotiation. HEVC simulates a 0.5.2 sender.
	focus := "focus"
	if fast && !hevc {
		send(c, "cursor_stream")
		focus = "focus_cursor"
	}
	send(c, "access")
	got := make(chan bool, 1)
	ackRate := make(chan bool, 1)
	go func() {
		expected := []string{focus, "sync 0", "m 100 200", "b 0 1", "b 0 0", "k 65 1", "k 65 0"}
		for r.Scan() {
			if strings.HasPrefix(r.Text(), "rate ") {
				select {
				case ackRate <- true:
				default:
				}
			}
			if len(expected) > 0 && r.Text() == expected[0] {
				expected = expected[1:]
				if r.Text() == focus {
					send(c, "focus_ok")
				}
				if len(expected) == 0 {
					send(c, "input_ok")
					send(c, "cursor_ok")
					got <- true
				}
			}
			if r.Text() == "ping" {
				send(c, "pong")
			}
		}
	}()
	if v, e := mirrorClient(client, "127.0.0.1", "bad pin"); e == nil {
		v.Close()
		t.Fatal("server pin")
	}
	if v, e := mirrorClient(server, "127.0.0.1", pin); e == nil {
		v.Close()
		t.Fatal("unknown client")
	}
	var v *tls.Conn
	var e error
	if fast {
		v, e = mirrorClient(client, "127.0.0.1", pin)
	} else {
		v, e = tls.Dial("tcp4", net.JoinHostPort("127.0.0.1", port), &tls.Config{
			MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{client}, NextProtos: []string{mediaProtocol},
			InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
				if fingerprint(st) != pin || st.NegotiatedProtocol != mediaProtocol {
					return fmt.Errorf("legacy pairing")
				}
				return nil
			}})
		if e == nil {
			var b [3]byte
			if _, err := io.ReadFull(v, b[:]); err != nil || string(b[:]) != "MC3" {
				t.Fatal("old media handshake")
			}
		}
	}
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewRGBA(image.Rect(0, 0, 1920, 1200))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(960, 0, 1920, 1200), image.NewUniform(color.RGBA{0, 0, 255, 255}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	jpeg.Encode(&buf, im, nil)
	video := packet('V', buf.Bytes())
	var frames [][]byte
	count := 45
	if fast {
		if v.ConnectionState().NegotiatedProtocol != mediaPro {
			t.Fatal("wrong ALPN")
		}
		file := "test.h264"
		if hevc {
			file = "test.hevc"
		}
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		sep := []byte{0, 0, 0, 1, 9}
		if hevc {
			sep[4] = 70
		}
		frames = bytes.Split(data, sep)[1:]
		count = len(frames)
		if count < 120 {
			t.Fatalf("only %d frames", count)
		}
	}
	start := time.Now()
	for i := 0; i < count; i++ {
		if fast {
			tag, aud := byte('H'), byte(9)
			if hevc {
				tag = 'X'
				aud = 70
			}
			video = packet(tag, append([]byte{0, 0, 0, 1, aud}, frames[i]...))
		}
		if fast && i > 0 && i%30 == 0 {
			var m [10]byte
			binary.LittleEndian.PutUint64(m[:], uint64(time.Since(start).Milliseconds()))
			m[8] = 120
			m[9] = 1
			if _, e = v.Write(packet('T', m[:])); e != nil {
				t.Fatal(e)
			}
		}
		if _, e = v.Write(video); e != nil {
			t.Fatal(e)
		}
		if _, e = v.Write(packet('A', make([]byte, 1920))); e != nil {
			t.Fatal(e)
		}
		if fast {
			time.Sleep(time.Until(start.Add(time.Duration(i+1) * time.Second / 120)))
		} else {
			time.Sleep(time.Millisecond * 34)
		}
	}
	if fast {
		select {
		case <-ackRate:
		default:
			t.Error("missing rate echo")
		}
	}
	send(c, "denied")
	time.Sleep(140 * time.Millisecond)
	v.Close()
	select {
	case <-got:
	default:
		t.Error("focus and input messages missing")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
func TestMediaLimits(t *testing.T) {
	for _, x := range []struct {
		tag  byte
		size uint32
	}{{'T', 9}, {'T', 11}, {'F', 32}, {'H', maxFrame + 1}, {'H', 0}, {'V', maxFrame + 1}, {'V', 0}, {'A', 3}, {'P', 10}} {
		if validSize(x.tag, x.size) {
			t.Fatal("invalid packet allowed")
		}
	}
}

func init() {
	if p := os.Getenv("MC_TEST_PORT"); p != "" {
		port = p
	}
}

func TestAVCC(t *testing.T) {
	if idr, ok := convertAnnex([]byte{0, 0, 0, 3, 38, 1, 5}, true); !ok || !idr {
		t.Fatal("HEVC keyframe")
	}
	if idr, ok := convertAnnex([]byte{0, 0, 0, 3, 2, 1, 5}, true); !ok || idr {
		t.Fatal("HEVC predicted frame")
	}
	d := []byte{0, 0, 0, 2, 6, 1, 0, 0, 0, 3, 0x65, 9, 2}
	if idr, ok := annexUnits(d); !idr || !ok || d[3] != 1 || d[9] != 1 {
		t.Fatal("IDR conversion")
	}
	if idr, ok := annexUnits([]byte{0, 0, 0, 2, 0x41, 7}); idr || !ok {
		t.Fatal("P conversion")
	}
	for _, p := range [][]byte{nil, {0, 0, 0, 2, 9}, {0, 0, 0, 0, 1}, {255, 255, 255, 255, 1}} {
		if _, ok := annexUnits(p); ok {
			t.Fatal("malformed AVC")
		}
	}
}

package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func startTestLink(t *testing.T) (string, io.Writer, func(string)) {
	return startTestLinkWithMedia(t, nil)
}

func startTestLinkWithMedia(t *testing.T, media io.Writer) (string, io.Writer, func(string)) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	exe := os.Getenv("MC_TEST_LINK")
	if exe == "" {
		exe = "../stage/Link.exe"
	}
	cmd := exec.Command(exe)
	cmd.Stderr = media
	wr, _ := cmd.StdinPipe()
	rd, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wr.Close(); cmd.Wait() })
	r := bufio.NewReader(rd)
	expect := func(v string) {
		t.Helper()
		s, e := r.ReadString('\n')
		if e != nil || strings.TrimSpace(s) != v {
			t.Fatalf("want %s got %q %v", v, s, e)
		}
	}
	expect("LISTEN false")
	t.Setenv("APPDATA", t.TempDir())
	return tmp, wr, expect
}

func TestExtendedDisplayTransition(t *testing.T) {
	// Let a real receiver sit beyond BOTH old read deadlines. The same two
	// TLS connections must still work afterwards, without another pairing.
	media, output := io.Pipe()
	defer media.Close()
	_, wr, expect := startTestLinkWithMedia(t, output)
	cert := setup()
	fmt.Fprintln(wr, "pair")
	expect("PAIR")
	c, code := dialTestLink(t, cert)
	defer c.Close()
	expect("CHECK " + code + " 127.0.0.1")
	fmt.Fprintln(wr, "yes "+code)
	s := lineReader(c)
	if !s.Scan() || s.Text() != "OK" || !s.Scan() || s.Text() != "ping" {
		t.Fatal("no pairing probe")
	}
	send(c, "pong")
	expect("ON 127.0.0.1")
	v, err := mirrorClient(cert, "127.0.0.1", fingerprint(c.ConnectionState()))
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	probe := packet('T', []byte{1, 0, 0, 0, 0, 0, 0, 0, 60, 1})
	check := func() {
		t.Helper()
		if _, err := v.Write(probe); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(probe))
		if _, err := io.ReadFull(media, buf); err != nil || string(buf) != string(probe) {
			t.Fatalf("lost media during lid transition: %x %v", buf, err)
		}
	}
	check()
	time.Sleep(10500 * time.Millisecond)
	send(c, "access")
	expect("access")
	check()
	fmt.Fprintln(wr, "stopvideo")
	var end [5]byte
	if _, err := io.ReadFull(media, end[:]); err != nil || end != [5]byte{'E'} {
		t.Fatalf("explicit disconnect ignored: %x %v", end, err)
	}
}

func dialTestLink(t *testing.T, cert tls.Certificate) (*tls.Conn, string) {
	t.Helper()
	c, e := tls.Dial("tcp4", "127.0.0.1:"+port, &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if e != nil {
		t.Fatal(e)
	}
	_, code, e := auth(c)
	if e != nil {
		t.Fatal(e)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	return c, code
}

func TestPair(t *testing.T) {
	tmp, wr, expect := startTestLink(t)
	cert := setup()
	connect := func() (*tls.Conn, string) { return dialTestLink(t, cert) }
	c, _ := connect()
	if lineReader(c).Scan() {
		t.Fatal("unexpected connection before pairing")
	}
	c.Close()
	fmt.Fprintln(wr, "pair")
	expect("PAIR")
	c, code := connect()
	expect("CHECK " + code + " 127.0.0.1")
	fmt.Fprintln(wr, "yes "+code)
	s := lineReader(c)
	if !s.Scan() || s.Text() != "OK" || !s.Scan() || s.Text() != "ping" {
		t.Fatal("missing confirmation probe")
	}
	if _, e := os.Stat(tmp + "/MacCast-Link/trusted"); !os.IsNotExist(e) {
		t.Fatal("trusted before the Mac confirmed")
	}
	send(c, "input_v4")
	expect("ON 127.0.0.1")
	expect("input_v4")
	v, err := mirrorClient(cert, "127.0.0.1", fingerprint(c.ConnectionState()))
	if err != nil {
		t.Fatal(err)
	}
	v.SetReadDeadline(time.Now().Add(2 * time.Second))
	fmt.Fprintln(wr, "stopvideo")
	var b [1]byte
	if n, e := v.Read(b[:]); n != 0 || e != io.EOF {
		t.Fatalf("stopvideo should close only the media stream: %v", e)
	}
	v.Close()
	send(c, "access")
	expect("access")
	text := "clip " + base64.StdEncoding.EncodeToString([]byte("剪贴板 ✓ 你好"))
	for _, v := range []string{"focus", "m 420 340", "k 162 1", "k 67 1", "k 67 0", "k 162 0", "sync 1", text, "blur"} {
		fmt.Fprintln(wr, v)
		for {
			if !s.Scan() {
				t.Fatal("link down")
			}
			if s.Text() != "ping" {
				break
			}
		}
		if s.Text() != v {
			t.Fatal("mismatched command")
		}
	}
	send(c, text)
	expect(text)
	c.Close()
	expect("OFF")
	trusted := cert
	t.Setenv("APPDATA", t.TempDir())
	cert = setup()
	c, _ = connect()
	if lineReader(c).Scan() {
		t.Fatal("untrusted client accepted")
	}
	c.Close()
	cert = trusted
	// A stalled handshake must not delay either trusted connection.
	stalled, err := net.Dial("tcp4", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	started := time.Now()
	c, _ = connect()
	expect("ON 127.0.0.1")
	if time.Since(started) > 3*time.Second {
		t.Fatal("slow handshake blocked another client")
	}
	replacement, _ := connect()
	defer replacement.Close()
	expect("OFF")
	expect("ON 127.0.0.1")
	send(replacement, "access")
	expect("access")
	fmt.Fprintln(wr, "forget")
	expect("OFF")
	expect("LISTEN false")
	c.Close()
	if _, e := os.Stat(tmp + "/MacCast-Link/trusted"); !os.IsNotExist(e) {
		t.Fatal("forget failed")
	}
}

func TestPendingCancelled(t *testing.T) {
	t.Run("immediate", func(t *testing.T) {
		tmp, wr, expect := startTestLink(t)
		cert := setup()
		for _, stage := range []string{"before yes", "after OK", "invalid reply"} {
			fmt.Fprintln(wr, "pair")
			expect("PAIR")
			c, code := dialTestLink(t, cert)
			expect("CHECK " + code + " 127.0.0.1")
			if stage != "before yes" {
				fmt.Fprintln(wr, "yes "+code)
				s := lineReader(c)
				if !s.Scan() || s.Text() != "OK" || !s.Scan() || s.Text() != "ping" {
					t.Fatal("missing probe", stage)
				}
			}
			started := time.Now()
			if stage == "invalid reply" {
				send(c, "not a confirmation")
			} else {
				c.Close()
			}
			expect("CANCEL")
			expect("LISTEN false")
			if time.Since(started) > 2*time.Second {
				t.Fatal("pending connection was not released promptly", stage)
			}
			c.Close()
			if stage == "before yes" {
				fmt.Fprintln(wr, "yes "+code)
				expect("LISTEN false")
			}
			if _, e := os.Stat(tmp + "/MacCast-Link/trusted"); !os.IsNotExist(e) {
				t.Fatal("cancelled pairing wrote trusted", stage)
			}
		}
		fmt.Fprintln(wr, "pair")
		expect("PAIR")
		c, code := dialTestLink(t, cert)
		defer c.Close()
		expect("CHECK " + code + " 127.0.0.1")
		fmt.Fprintln(wr, "yes "+code)
		s := lineReader(c)
		if !s.Scan() || s.Text() != "OK" || !s.Scan() || s.Text() != "ping" {
			t.Fatal("missing new probe")
		}
		send(c, "pong")
		expect("ON 127.0.0.1")
	})
	t.Run("timeout", func(t *testing.T) {
		bin := t.TempDir() + "/Link.exe"
		flags := fmt.Sprintf("-X main.port=%s -X main.confirmWait=400ms", port)
		if out, err := exec.Command("go", "build", "-ldflags", flags, "-o", bin, ".").CombinedOutput(); err != nil {
			t.Fatalf("build timeout helper: %v\n%s", err, out)
		}
		t.Setenv("MC_TEST_LINK", bin)
		tmp, wr, expect := startTestLink(t)
		cert := setup()
		fmt.Fprintln(wr, "pair")
		expect("PAIR")
		c, code := dialTestLink(t, cert)
		defer c.Close()
		expect("CHECK " + code + " 127.0.0.1")
		fmt.Fprintln(wr, "yes "+code)
		s := lineReader(c)
		if !s.Scan() || s.Text() != "OK" || !s.Scan() || s.Text() != "ping" {
			t.Fatal("missing probe")
		}
		expect("CANCEL")
		expect("LISTEN false")
		if _, e := os.Stat(tmp + "/MacCast-Link/trusted"); !os.IsNotExist(e) {
			t.Fatal("timed out pairing wrote trusted")
		}
	})
}

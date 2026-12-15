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

func TestPair(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	exe := os.Getenv("MC_TEST_LINK")
	if exe == "" {
		exe = "../stage/Link.exe"
	}
	cmd := exec.Command(exe)
	wr, _ := cmd.StdinPipe()
	rd, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { wr.Close(); cmd.Process.Kill(); cmd.Wait() }()
	r := bufio.NewReader(rd)
	expect := func(v string) {
		s, e := r.ReadString('\n')
		if e != nil || strings.TrimSpace(s) != v {
			t.Fatalf("want %s got %q %v", v, s, e)
		}
	}
	expect("LISTEN false")
	t.Setenv("APPDATA", t.TempDir())
	cert := setup()
	connect := func() (net.Conn, string) {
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
	expect("ON 127.0.0.1")
	s := lineReader(c)
	if !s.Scan() || s.Text() != "OK" {
		t.Fatal("not paired")
	}
	v, err := mirrorClient(cert, "127.0.0.1", fingerprint(c.(*tls.Conn).ConnectionState()))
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
	c, _ = connect()
	expect("ON 127.0.0.1")
	fmt.Fprintln(wr, "forget")
	expect("OFF")
	expect("LISTEN false")
	c.Close()
	if _, e := os.Stat(tmp + "/MacCast-Link/trusted"); !os.IsNotExist(e) {
		t.Fatal("forget failed")
	}
}

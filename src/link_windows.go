package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

type candidate struct {
	c              *tls.Conn
	peer, code, ip string
}

var confirmWait string

func main() {
	cert := setup()
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert, NextProtos: []string{mediaPro, mediaFast, mediaProtocol}}
	ln, e := net.Listen("tcp4", ":"+port)
	if e != nil {
		fmt.Println("ERROR", port)
		return
	}
	defer ln.Close()
	events := make(chan candidate)
	commands := make(chan string, 1024)
	type response struct {
		conn *tls.Conn
		text string
	}
	replies := make(chan response, 20)
	go func() {
		s := lineReader(os.Stdin)
		for s.Scan() {
			commands <- s.Text()
		}
		close(commands)
	}()
	go func() {
		slots := make(chan struct{}, 16)
		for {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			ip := conn.RemoteAddr().(*net.TCPAddr).IP.String()
			if !local(ip) {
				conn.Close()
				continue
			}
			select {
			case slots <- struct{}{}:
				go func() {
					defer func() { <-slots }()
					c := tls.Server(conn, cfg)
					id, code, err := auth(c)
					if err != nil {
						c.Close()
						return
					}
					events <- candidate{c, id, code, ip}
				}()
			default:
				conn.Close()
			}
		}
	}()
	var current, pending candidate
	var video *tls.Conn
	var extendedControl atomic.Pointer[tls.Conn]
	closedVideo := make(chan *tls.Conn, 1)
	var until, confirmUntil time.Time
	tick := time.NewTicker(time.Second)
	trusted := load("trusted")
	fmt.Println("LISTEN", trusted != "")
	drop := func() {
		if video != nil {
			video.Close()
		}
		if current.c != nil {
			current.c.Close()
			current = candidate{}
			fmt.Println("OFF")
		}
	}
	reject := func() {
		if pending.c != nil {
			pending.c.Close()
			pending = candidate{}
		}
		until, confirmUntil = time.Time{}, time.Time{}
	}
	cancel := func() {
		reject()
		fmt.Println("CANCEL")
		fmt.Println("LISTEN", trusted != "")
	}
	// One scanner owns the connection from CHECK through the entire session.
	watch := func(c *tls.Conn, deadline time.Time) {
		c.SetReadDeadline(deadline)
		go func() {
			s := lineReader(c)
			for s.Scan() {
				replies <- response{c, s.Text()}
				timeout := 7 * time.Second
				if extendedControl.Load() == c {
					timeout = extendedReadTimeout
				}
				c.SetReadDeadline(time.Now().Add(timeout))
			}
			replies <- response{c, "OFF"}
		}()
	}
	connect := func(p candidate) {
		drop()
		if send(p.c, "OK") != nil {
			p.c.Close()
			return
		}
		current = p
		watch(p.c, time.Now().Add(7*time.Second))
		fmt.Println("ON", p.ip)
	}
	for {
		select {
		case ended := <-closedVideo:
			if ended == video {
				video = nil
			}
		case p := <-events:
			if proto := p.c.ConnectionState().NegotiatedProtocol; proto == mediaProtocol || proto == mediaFast || proto == mediaPro {
				if current.c == nil || trusted == "" || p.peer != trusted || p.ip != current.ip || video != nil {
					p.c.Close()
					continue
				}
				video = p.c
				go func(c, control *tls.Conn) {
					relay(c, os.Stderr, func() {
						extendedControl.Store(control)
						control.SetReadDeadline(time.Now().Add(extendedReadTimeout))
					})
					if extendedControl.CompareAndSwap(control, nil) {
						control.SetReadDeadline(time.Now().Add(7 * time.Second))
					}
					closedVideo <- c
				}(p.c, current.c)
				continue
			}
			if p.peer == trusted && trusted != "" {
				connect(p)
			} else if trusted == "" && time.Now().Before(until) && pending.c == nil {
				pending = p
				watch(p.c, until)
				fmt.Println("CHECK", p.code, p.ip)
			} else {
				p.c.Close()
			}
		case v := <-replies:
			if v.conn == pending.c {
				if !time.Now().Before(confirmUntil) {
					cancel()
					continue
				}
				switch v.text {
				case "pong", "input_v4", "cursor_stream", "access", "denied":
				default:
					cancel()
					continue
				}
				if save("trusted", pending.peer) != nil {
					cancel()
					fmt.Println("ERROR identity")
					continue
				}
				trusted, current = pending.peer, pending
				pending = candidate{}
				until, confirmUntil = time.Time{}, time.Time{}
				current.c.SetReadDeadline(time.Now().Add(7 * time.Second))
				fmt.Println("ON", current.ip)
			}
			if v.conn == current.c {
				switch v.text {
				case "OFF":
					drop()
				case "access", "denied", "input_v4", "cursor_stream", "focus_ok", "input_ok", "cursor_ok", "cursor_failed":
					fmt.Println(v.text)
				default:
					if strings.HasPrefix(v.text, "clip ") {
						fmt.Println(v.text)
					}
				}
			}
		case v, ok := <-commands:
			if !ok {
				return
			}
			switch v {
			case "stopvideo":
				if video != nil {
					video.Close()
				}
			case "pair":
				if trusted == "" && pending.c == nil {
					until = time.Now().Add(90 * time.Second)
					fmt.Println("PAIR")
				}
			case "cancel":
				cancel()
			case "forget":
				drop()
				reject()
				save("trusted", "")
				trusted = load("trusted")
				fmt.Println("LISTEN", trusted != "")
			default:
				if strings.HasPrefix(v, "yes ") {
					if pending.c == nil || v != "yes "+pending.code || !time.Now().Before(until) {
						reject()
						fmt.Println("LISTEN", trusted != "")
						continue
					}
					if send(pending.c, "OK") != nil || send(pending.c, "ping") != nil {
						cancel()
						continue
					}
					confirmUntil = until
					if d, err := time.ParseDuration(confirmWait); err == nil && d > 0 {
						if capAt := time.Now().Add(d); capAt.Before(confirmUntil) {
							confirmUntil = capAt
						}
					}
					until = time.Time{}
					pending.c.SetReadDeadline(confirmUntil)
				} else if current.c != nil && send(current.c, v) != nil {
					drop()
				}
			}
		case <-tick.C:
			if (!until.IsZero() && time.Now().After(until)) || (!confirmUntil.IsZero() && time.Now().After(confirmUntil)) {
				cancel()
			}
			if current.c != nil && send(current.c, "ping") != nil {
				drop()
			}
		}
	}
}

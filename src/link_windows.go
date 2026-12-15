package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

type candidate struct {
	c              *tls.Conn
	peer, code, ip string
}

func main() {
	cert := setup()
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert, NextProtos: []string{mediaPro, mediaFast, mediaProtocol}}
	ln, e := net.Listen("tcp4", ":"+port)
	if e != nil {
		fmt.Println("ERROR 47632")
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
			c := tls.Server(conn, cfg)
			id, code, err := auth(c)
			if err != nil {
				c.Close()
				continue
			}
			events <- candidate{c, id, code, ip}
		}
	}()
	var current, pending candidate
	var video *tls.Conn
	closedVideo := make(chan *tls.Conn, 1)
	var until time.Time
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
	}
	connect := func(p candidate) {
		drop()
		current = p
		if send(p.c, "OK") != nil {
			drop()
			return
		}
		fmt.Println("ON", p.ip)
		go func() {
			s := lineReader(p.c)
			for {
				p.c.SetReadDeadline(time.Now().Add(7 * time.Second))
				if !s.Scan() {
					break
				}
				v := s.Text()
				if strings.HasPrefix(v, "clip ") || v == "access" || v == "denied" || v == "input_v4" || v == "focus_ok" || v == "input_ok" || v == "cursor_ok" || v == "cursor_failed" {
					replies <- response{p.c, v}
				}
			}
			replies <- response{p.c, "OFF"}
		}()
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
				go func(c *tls.Conn) { relay(c, os.Stderr); closedVideo <- c }(p.c)
				continue
			}
			if p.peer == trusted && trusted != "" && current.c == nil {
				connect(p)
			} else if trusted == "" && time.Now().Before(until) && pending.c == nil {
				pending = p
				fmt.Println("CHECK", p.code, p.ip)
			} else {
				p.c.Close()
			}
		case v := <-replies:
			if v.conn == current.c {
				if v.text == "OFF" {
					drop()
				} else {
					fmt.Println(v.text)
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
				if trusted == "" {
					until = time.Now().Add(90 * time.Second)
					fmt.Println("PAIR")
				}
			case "cancel":
				reject()
				until = time.Time{}
				fmt.Println("CANCEL")
			case "forget":
				drop()
				reject()
				until = time.Time{}
				save("trusted", "")
				trusted = load("trusted")
				fmt.Println("LISTEN", trusted != "")
			default:
				if strings.HasPrefix(v, "yes ") {
					if pending.c != nil && v == "yes "+pending.code && time.Now().Before(until) {
						if save("trusted", pending.peer) != nil {
							reject()
							fmt.Println("ERROR identity")
							continue
						}
						trusted = pending.peer
						until = time.Time{}
						connect(pending)
						pending = candidate{}
					}
				} else if current.c != nil && send(current.c, v) != nil {
					drop()
				}
			}
		case <-tick.C:
			if !until.IsZero() && time.Now().After(until) {
				reject()
				until = time.Time{}
				fmt.Println("CANCEL")
			}
			if current.c != nil && send(current.c, "ping") != nil {
				drop()
			}
		}
	}
}

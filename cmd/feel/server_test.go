package main

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// serveTest serves a lab without a game and returns a way to send it requests.
func serveTest(t *testing.T, l *lab) func(limit time.Duration, method, path, body string, header ...string) (int, string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	l.cmds = make(chan func(), 64)
	go func() { _ = l.serve(ln, addr) }()
	go func() {
		for f := range l.cmds {
			f()
			l.answer()
		}
	}()
	return func(limit time.Duration, method, path, body string, header ...string) (int, string) {
		r, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		r.Header.Set("X-Feel", "1")
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		res, err := (&http.Client{Timeout: limit}).Do(r)
		if err != nil {
			return 0, err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
}

func TestCommandsWorkWhileAPictureNeverComes(t *testing.T) {
	send := serveTest(t, &lab{cur: playing, speed: 1})
	send(100*time.Millisecond, "GET", "/api/frame.png", "")
	go send(time.Second, "GET", "/api/strip.png", "")
	time.Sleep(50 * time.Millisecond)
	if code, body := send(500*time.Millisecond, "POST", "/api/do", `{"op":"speed","n":1}`); code != http.StatusOK {
		t.Errorf("a command got %d %s", code, body)
	}
}

func TestCommandsThatCannotWorkYetAreRefused(t *testing.T) {
	c := newClip("Clip", "Desktop", nil, 0, 60)
	for name, l := range map[string]*lab{
		`{"op":"keep","n":2}`:               {cur: playing},
		`{"op":"keep"}`:                     {cur: playing, active: &guest{pos: 90}},
		`{"op":"keep","n":-1}`:              {cur: playing, active: &guest{pos: 90}},
		`{"op":"note","text":"too bouncy"}`: {clips: []*clip{c}},
	} {
		l.clipPath = t.TempDir() + "/clips.json"
		if code, body := serveTest(t, l)(time.Second, "POST", "/api/do", name); code != http.StatusBadRequest {
			t.Errorf("%s got %d %s", name, code, body)
		}
	}
}

func TestOtherWebsitesCannotAskForStrips(t *testing.T) {
	send := serveTest(t, &lab{cur: playing})
	for site, want := range map[string]int{"cross-site": http.StatusForbidden, "same-site": http.StatusForbidden, "same-origin": http.StatusBadRequest, "none": http.StatusBadRequest} {
		if code, body := send(time.Second, "GET", "/api/strip.png", "", "Sec-Fetch-Site", site); code != want {
			t.Errorf("%s got %d %s", site, code, body)
		}
	}
}

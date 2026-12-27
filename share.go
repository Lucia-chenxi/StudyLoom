package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

type Share struct {
	mu                           sync.Mutex
	course, theme, code, session string
	tries                        int
	expires                      time.Time
	server                       *http.Server
	timer                        *time.Timer
}

func (p *Share) trusted(r *http.Request) bool {
	cookie, e := r.Cookie("studyloom_pair")
	if e != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session != "" && time.Now().Before(p.expires) && subtle.ConstantTimeCompare([]byte(p.session), []byte(cookie.Value)) == 1
}
func (p *Share) pair(w http.ResponseWriter, r *http.Request) {
	var data struct {
		Code string `json:"code"`
	}
	if getJSON(r, &data) != nil {
		http.Error(w, "invalid", 400)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tries++
	if p.session != "" || p.tries > 5 || time.Now().After(p.expires) || subtle.ConstantTimeCompare([]byte(data.Code), []byte(p.code)) != 1 {
		reply(w, 403, map[string]string{"error": "连接码无效或已使用。连续输错 5 次后，请在电脑上重新开启。"})
		return
	}
	p.session = newID() + newID() + newID()
	p.code = ""
	http.SetCookie(w, &http.Cookie{Name: "studyloom_pair", Value: p.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 7200})
	reply(w, 200, true)
}
func privateAddress() (string, error) {
	ifaces, e := net.Interfaces()
	if e != nil {
		return "", e
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, a := range addresses {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && p.Addr().Is4() && p.Addr().IsPrivate() {
				return p.Addr().String(), nil
			}
		}
	}
	return "", errors.New("没有找到可用的局域网地址，请连接可信的 Wi-Fi。")
}
func (s *Server) stopShare() {
	s.mu.Lock()
	p := s.sharing
	s.sharing = nil
	s.mu.Unlock()
	if p != nil {
		p.timer.Stop()
		p.server.Close()
	}
}
func (s *Server) share(id, theme string) (map[string]string, error) {
	if _, e := s.lib.load(id, false); e != nil {
		return nil, e
	}
	ip, err := privateAddress()
	if err != nil {
		return nil, err
	}
	return s.listenShare(ip, id, theme)
}
func (s *Server) listenShare(ip, id, theme string) (map[string]string, error) {
	if !validTheme(theme) {
		theme = "pink"
	}
	code, e := rand.Int(rand.Reader, big.NewInt(100000000))
	if e != nil {
		return nil, e
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(ip, "0"))
	if e != nil {
		return nil, errors.New("无法打开局域网连接。")
	}
	host := ln.Addr().String()
	addr := "http://" + host + "/"
	image, e := qr.Encode(addr, qr.Medium, 324)
	if e != nil {
		ln.Close()
		return nil, e
	}
	s.stopShare()
	mobile := newServer(s.ctx, s.lib, host)
	httpd := &http.Server{Handler: mobile, ReadHeaderTimeout: 8 * time.Second, MaxHeaderBytes: 32 << 10, IdleTimeout: 60 * time.Second}
	p := &Share{course: id, theme: theme, code: fmt.Sprintf("%08d", code), expires: time.Now().Add(2 * time.Hour), server: httpd}
	mobile.restricted = p
	response := map[string]string{"qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image), "url": addr, "code": p.code}
	s.mu.Lock()
	s.sharing = p
	p.timer = time.AfterFunc(2*time.Hour, func() {
		s.mu.Lock()
		if s.sharing == p {
			s.sharing = nil
		}
		s.mu.Unlock()
		httpd.Close()
	})
	s.mu.Unlock()
	go httpd.Serve(ln)
	return response, nil
}

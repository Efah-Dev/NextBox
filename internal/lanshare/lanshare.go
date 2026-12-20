// Package lanshare passes a backup from one NextBox to another on the same
// network, without any server in between (局域网分享).
//
// A computer always connects out (its firewall would stop a phone coming
// in): a phone shares (the computer fetches) or waits to receive (the
// computer pushes, ModeReceive).
//
// The sharing side serves the backup once, sealed with a key made from a
// six-digit code and, when the other side scans a QR code, a random secret
// in it. It answers discovery broadcasts so that a computer can list the
// phones that share. A share lasts a few minutes, ends after one transfer,
// and gives up after five wrong codes.
package lanshare

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nextbox/internal/i18n"
)

const (
	// DiscoveryPort is the UDP port sharers listen on for "who shares?".
	DiscoveryPort = 47100
	// SharePort is the TCP port a share is served on when it is free (the
	// same number as the discovery port). With a port that is known, the
	// other device can look for shares by itself where broadcasts do not
	// get through (see Discover), and an address can be typed without one.
	SharePort   = 47100
	discoverMsg = "NEXTBOX-DISCOVER-1"
	// TTL is how long a share stays open.
	TTL = 5 * time.Minute
	// MaxTries is how many wrong codes end a share.
	MaxTries   = 5
	iterations = 120_000
	scheme     = "nextbox://share"
)

// Meta describes a share, before the code is given.
type Meta struct {
	App      string   `json:"app"`
	ID       string   `json:"id"`
	Device   string   `json:"device"`
	Platform string   `json:"platform"` // "windows" or "android"
	Port     int      `json:"port"`
	Addrs    []string `json:"addrs"` // the device's LAN addresses
	Mode     string   `json:"mode"`  // ModeShare or ModeReceive
	Salt     string   `json:"salt"`
	Secret   bool     `json:"secret"` // the key needs the secret of the QR code too
	Summary  Summary  `json:"summary"`
	Host     string   `json:"host,omitempty"` // filled in by Discover: where it answered from
}

// Summary is what the share holds, to show before taking it.
type Summary struct {
	Groups   int  `json:"groups"`
	Nodes    int  `json:"nodes"`
	Policies int  `json:"policies"`
	Rules    int  `json:"rules"`
	Settings bool `json:"settings"`
}

// What a device on the network offers.
const (
	ModeShare   = "share"   // it serves a backup (Fetch)
	ModeReceive = "receive" // it waits for one (Push)
)

// Status of a share.
const (
	Waiting = "waiting"
	Done    = "done"
	Expired = "expired"
	Failed  = "failed" // too many wrong codes
	Stopped = "stopped"
)

// Share is an open share.
type Share struct {
	Code    string    `json:"code"`   // the six digits
	Secret  string    `json:"secret"` // in the QR code; "" when the code alone opens it
	Port    int       `json:"port"`
	Addrs   []string  `json:"addrs"` // this device's LAN addresses
	Expires time.Time `json:"expires"`

	meta     Meta
	sealed   []byte
	received []byte // ModeReceive: what was pushed
	key      []byte
	srv      *http.Server
	udp      net.PacketConn
	mu       sync.Mutex
	status   string
	tries    int
	peer     string
	done     chan struct{}
	once     sync.Once
}

// Start opens a share of data. withSecret puts a random secret in the QR
// code (the other side scans it); without it the code alone opens it (the
// other side types it).
func Start(data []byte, sum Summary, device, platform string, withSecret bool) (*Share, error) {
	return start(ModeShare, data, sum, device, platform, withSecret, nil)
}

// StartWith is Start with the device's LAN addresses given (Android cannot
// list its interfaces; nil looks them up).
func StartWith(data []byte, sum Summary, device, platform string, withSecret bool, addrs []string) (*Share, error) {
	return start(ModeShare, data, sum, device, platform, withSecret, addrs)
}

// Receive waits for another NextBox to push a backup with the code shown
// here (a computer sending to a phone). Received gives it once Done.
func Receive(device, platform string, addrs []string) (*Share, error) {
	return start(ModeReceive, nil, Summary{}, device, platform, false, addrs)
}

// Received is what was pushed to a receiving share (nil before).
func (s *Share) Received() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.received
}

func start(mode string, data []byte, sum Summary, device, platform string, withSecret bool, addrs []string) (*Share, error) {
	code, err := randomCode()
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	id := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	rand.Read(id)
	secret := ""
	if withSecret {
		b := make([]byte, 24)
		rand.Read(b)
		secret = base64.RawURLEncoding.EncodeToString(b)
	}
	key, err := deriveKey(code, secret, salt)
	if err != nil {
		return nil, err
	}
	var sealed []byte
	if mode == ModeShare {
		if sealed, err = seal(key, data); err != nil {
			return nil, err
		}
	}
	if len(addrs) == 0 {
		addrs = LocalAddrs()
	}
	if addrs == nil {
		addrs = []string{}
	}
	// the known port when it is free, any other one otherwise (a second
	// share on this device, or another program on the port)
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(SharePort))
	if err != nil {
		ln, err = net.Listen("tcp", ":0")
	}
	if err != nil {
		return nil, err
	}
	s := &Share{
		Code: code, Secret: secret, Port: ln.Addr().(*net.TCPAddr).Port, Addrs: addrs,
		Expires: time.Now().Add(TTL), sealed: sealed, key: key, status: Waiting, done: make(chan struct{}),
	}
	s.meta = Meta{App: "NextBox", ID: hex.EncodeToString(id), Device: device, Platform: platform, Port: s.Port, Addrs: addrs, Mode: mode,
		Salt: base64.RawURLEncoding.EncodeToString(salt), Secret: withSecret, Summary: sum}
	mux := http.NewServeMux()
	mux.HandleFunc("/nb/meta", s.serveMeta)
	mux.HandleFunc("/nb/data", s.serveData)
	mux.HandleFunc("/nb/push", s.servePush)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go s.srv.Serve(ln)
	// discovery: a port of its own; a second share on this device just is
	// not found by broadcast (it can still be typed in)
	if pc, err := net.ListenPacket("udp4", ":"+strconv.Itoa(DiscoveryPort)); err == nil {
		s.udp = pc
		go s.answerDiscovery()
	}
	go func() {
		select {
		case <-time.After(TTL):
			s.finish(Expired)
		case <-s.done:
		}
	}()
	return s, nil
}

// URI is what the QR code holds: the first address, the code and the secret.
func (s *Share) URI() string {
	q := url.Values{}
	for _, a := range s.Addrs {
		q.Add("h", net.JoinHostPort(a, strconv.Itoa(s.Port)))
	}
	if len(s.Addrs) == 0 {
		q.Set("h", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.Port)))
	}
	q.Set("c", s.Code)
	if s.Secret != "" {
		q.Set("k", s.Secret)
	}
	return scheme + "?" + q.Encode()
}

// Status is the share's state and, once done, who took it.
func (s *Share) Status() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, s.peer
}

// Stop ends the share.
func (s *Share) Stop() { s.finish(Stopped) }

func (s *Share) finish(status string) {
	s.once.Do(func() {
		s.mu.Lock()
		if s.status == Waiting {
			s.status = status
		}
		s.mu.Unlock()
		close(s.done)
		if s.udp != nil {
			s.udp.Close()
		}
		go func() {
			// let the last answer go out first
			time.Sleep(300 * time.Millisecond)
			s.srv.Close()
		}()
	})
}

func (s *Share) serveMeta(w http.ResponseWriter, r *http.Request) {
	if st, _ := s.Status(); st != Waiting {
		http.Error(w, "gone", http.StatusGone)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.meta)
}

func (s *Share) serveData(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.status != Waiting || s.meta.Mode != ModeShare {
		s.mu.Unlock()
		http.Error(w, "gone", http.StatusGone)
		return
	}
	want := proof(s.key, s.meta.ID)
	got, _ := hex.DecodeString(r.URL.Query().Get("proof"))
	if !hmac.Equal(want, got) {
		s.tries++
		left := MaxTries - s.tries
		s.mu.Unlock()
		if left <= 0 {
			s.finish(Failed)
		}
		w.Header().Set("X-Tries-Left", strconv.Itoa(max(left, 0)))
		http.Error(w, "wrong code", http.StatusForbidden)
		return
	}
	s.status = Done
	s.peer, _, _ = net.SplitHostPort(r.RemoteAddr)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(s.sealed)
	s.finish(Done)
}

// servePush takes the backup a computer sends to a receiving share.
func (s *Share) servePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "post", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	if s.status != Waiting || s.meta.Mode != ModeReceive {
		s.mu.Unlock()
		http.Error(w, "gone", http.StatusGone)
		return
	}
	want := proof(s.key, s.meta.ID)
	got, _ := hex.DecodeString(r.URL.Query().Get("proof"))
	if !hmac.Equal(want, got) {
		s.tries++
		left := MaxTries - s.tries
		s.mu.Unlock()
		if left <= 0 {
			s.finish(Failed)
		}
		w.Header().Set("X-Tries-Left", strconv.Itoa(max(left, 0)))
		http.Error(w, "wrong code", http.StatusForbidden)
		return
	}
	s.mu.Unlock()
	sealed, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, "read", http.StatusBadRequest)
		return
	}
	plain, err := open(s.key, sealed)
	if err != nil {
		http.Error(w, "damaged", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.received = plain
	s.status = Done
	s.peer, _, _ = net.SplitHostPort(r.RemoteAddr)
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
	s.finish(Done)
}

func (s *Share) answerDiscovery() {
	buf := make([]byte, 64)
	for {
		n, from, err := s.udp.ReadFrom(buf)
		if err != nil {
			return
		}
		if string(buf[:n]) != discoverMsg {
			continue
		}
		b, _ := json.Marshal(s.meta)
		s.udp.WriteTo(b, from)
	}
}

// Discover asks the network who shares and collects the answers for wait.
// Two ways at once: a broadcast, which every share answers, and asking each
// address of this device's own networks on SharePort. The second one finds
// a share where the broadcast or its answer is lost (access points that do
// not pass broadcasts on, a firewall that drops the answer, a broadcast that
// left through a virtual adapter).
func Discover(ctx context.Context, wait time.Duration) ([]Meta, error) {
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	probed := make(chan []Meta, 1)
	go func() {
		c, cancel := context.WithDeadline(ctx, deadline)
		defer cancel()
		probed <- probe(c, probeTargets(localNets()))
	}()
	out, err := broadcast(deadline)
	seen := map[string]bool{}
	for _, m := range out {
		seen[m.ID] = true
	}
	for _, m := range <-probed {
		if !seen[m.ID] {
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	if len(out) > 0 {
		err = nil
	}
	return out, err
}

// probeTargets lists the addresses to ask: the other hosts of each network
// (at most a /24 around this device's address), the likely LAN first.
func probeTargets(nets []*net.IPNet) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range nets {
		ip := n.IP.To4()
		if ip == nil {
			continue
		}
		ones, bits := n.Mask.Size()
		if bits != 32 || ones > 30 {
			continue
		}
		base := net.IPv4(ip[0], ip[1], ip[2], 0).To4()
		first, last := 1, 254
		if ones > 24 {
			size := 1 << (32 - ones)
			start := int(ip[3]) &^ (size - 1)
			first, last = start+1, start+size-2
		}
		for h := first; h <= last; h++ {
			a := net.IPv4(base[0], base[1], base[2], byte(h)).String()
			if a == ip.String() || seen[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
		}
		if len(out) > 254*6 {
			break
		}
	}
	return out
}

// probe asks each address for a share on SharePort, many at a time, until
// ctx ends. An address that does not take the connection at once is left.
func probe(ctx context.Context, addrs []string) []Meta {
	var (
		mu  sync.Mutex
		out []Meta
		wg  sync.WaitGroup
	)
	slots := make(chan struct{}, 96)
	for _, a := range addrs {
		if ctx.Err() != nil {
			break
		}
		host := net.JoinHostPort(a, strconv.Itoa(SharePort))
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			d := net.Dialer{Timeout: 350 * time.Millisecond}
			c, err := d.DialContext(ctx, "tcp4", host)
			if err != nil {
				return
			}
			c.Close()
			ic, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if m, err := Inspect(ic, host); err == nil {
				mu.Lock()
				// a device with several addresses answers on each of them
				if !slices.ContainsFunc(out, func(o Meta) bool { return o.ID == m.ID }) {
					out = append(out, m)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return out
}

// broadcast asks by UDP broadcast and collects the answers until deadline.
func broadcast(deadline time.Time) ([]Meta, error) {
	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	defer pc.Close()
	targets := append([]string{"255.255.255.255"}, broadcastAddrs()...)
	for _, t := range targets {
		pc.WriteTo([]byte(discoverMsg), &net.UDPAddr{IP: net.ParseIP(t), Port: DiscoveryPort})
	}
	pc.SetReadDeadline(deadline)
	seen := map[string]bool{}
	var out []Meta
	buf := make([]byte, 4096)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		var m Meta
		if json.Unmarshal(buf[:n], &m) != nil || m.App != "NextBox" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		ip, _, _ := net.SplitHostPort(from.String())
		m.Host = net.JoinHostPort(ip, strconv.Itoa(m.Port))
		out = append(out, m)
	}
	return out, nil
}

// ParseURIHosts reads a QR code made by URI: every address it names.
func ParseURIHosts(s string) (hosts []string, code, secret string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, scheme+"?") {
		return nil, "", "", false
	}
	q, err := url.ParseQuery(strings.TrimPrefix(s, scheme+"?"))
	if err != nil || len(q["h"]) == 0 || len(q.Get("c")) != 6 {
		return nil, "", "", false
	}
	return q["h"], q.Get("c"), q.Get("k"), true
}

// ParseURI reads a QR code made by URI (its first address).
func ParseURI(s string) (host, code, secret string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, scheme+"?") {
		return "", "", "", false
	}
	q, err := url.ParseQuery(strings.TrimPrefix(s, scheme+"?"))
	if err != nil || q.Get("h") == "" || len(q.Get("c")) != 6 {
		return "", "", "", false
	}
	return q.Get("h"), q.Get("c"), q.Get("k"), true
}

// ErrWrongCode: the code (or the QR secret) does not open the share.
var ErrWrongCode = errors.New("wrong code")

func client() *http.Client { return &http.Client{Timeout: 20 * time.Second} }

// Inspect asks a share what it holds; host is "ip:port".
func Inspect(ctx context.Context, host string) (Meta, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/nb/meta", nil)
	resp, err := client().Do(req)
	if err != nil {
		return Meta{}, errors.New(i18n.T("连不上对方：请确认两台设备在同一个局域网，对方还在分享"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Meta{}, errors.New(i18n.T("对方的分享已结束"))
	}
	var m Meta
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&m); err != nil || m.App != "NextBox" {
		return Meta{}, errors.New(i18n.T("对方不是 NextBox 的分享"))
	}
	m.Host = host
	return m, nil
}

// Reach asks each of hosts in turn (a device's addresses, its first
// reachable one wins) what it offers.
func Reach(ctx context.Context, hosts []string) (Meta, error) {
	var last error = errors.New(i18n.T("连不上对方：请确认两台设备在同一个局域网，对方还在分享"))
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 4*time.Second)
		m, err := Inspect(c, h)
		cancel()
		if err == nil {
			return m, nil
		}
		last = err
	}
	return Meta{}, last
}

// hostsOf is where a device can be reached: the address it answered from,
// then the others it named.
func hostsOf(m Meta) []string {
	out := []string{m.Host}
	for _, a := range m.Addrs {
		h := net.JoinHostPort(a, strconv.Itoa(m.Port))
		if h != m.Host {
			out = append(out, h)
		}
	}
	return out
}

// HostsOf lists where a found device can be reached.
func HostsOf(m Meta) []string { return hostsOf(m) }

// Push sends data to a receiving device (one of hosts) with the code it
// shows.
func Push(ctx context.Context, hosts []string, code string, data []byte) (Meta, error) {
	m, err := Reach(ctx, hosts)
	if err != nil {
		return m, err
	}
	if m.Mode != ModeReceive {
		return m, errors.New(i18n.T("对方没有在等待接收"))
	}
	salt, err := base64.RawURLEncoding.DecodeString(m.Salt)
	if err != nil {
		return m, errors.New(i18n.T("对方不是 NextBox 的分享"))
	}
	key, err := deriveKey(strings.ReplaceAll(strings.TrimSpace(code), " ", ""), "", salt)
	if err != nil {
		return m, err
	}
	sealed, err := seal(key, data)
	if err != nil {
		return m, err
	}
	u := "http://" + m.Host + "/nb/push?proof=" + hex.EncodeToString(proof(key, m.ID))
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(string(sealed)))
	resp, err := client().Do(req)
	if err != nil {
		return m, errors.New(i18n.T("连不上对方：请确认两台设备在同一个局域网，对方还在分享"))
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusOK:
		return m, nil
	case http.StatusForbidden:
		if resp.Header.Get("X-Tries-Left") == "0" {
			return m, errors.New(i18n.T("配对码输错太多次，这次分享已作废"))
		}
		return m, fmt.Errorf(i18n.T("配对码不对（还能试 %s 次）"), resp.Header.Get("X-Tries-Left"))
	default:
		return m, errors.New(i18n.T("对方的分享已结束"))
	}
}

// FetchAny is Fetch trying each of hosts.
func FetchAny(ctx context.Context, hosts []string, code, secret string) ([]byte, Meta, error) {
	m, err := Reach(ctx, hosts)
	if err != nil {
		return nil, m, err
	}
	return Fetch(ctx, m.Host, code, secret)
}

// Fetch takes the backup of the share at host with code (and the QR secret).
func Fetch(ctx context.Context, host, code, secret string) ([]byte, Meta, error) {
	m, err := Inspect(ctx, host)
	if err != nil {
		return nil, m, err
	}
	if m.Mode == ModeReceive {
		return nil, m, errors.New(i18n.T("对方在等待接收，不是在分享"))
	}
	if m.Secret && secret == "" {
		return nil, m, errors.New(i18n.T("这个分享需要扫码导入"))
	}
	salt, err := base64.RawURLEncoding.DecodeString(m.Salt)
	if err != nil {
		return nil, m, errors.New(i18n.T("对方不是 NextBox 的分享"))
	}
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	key, err := deriveKey(code, secret, salt)
	if err != nil {
		return nil, m, err
	}
	u := "http://" + host + "/nb/data?proof=" + hex.EncodeToString(proof(key, m.ID))
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := client().Do(req)
	if err != nil {
		return nil, m, errors.New(i18n.T("连不上对方：请确认两台设备在同一个局域网，对方还在分享"))
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		left := resp.Header.Get("X-Tries-Left")
		if left == "0" {
			return nil, m, errors.New(i18n.T("配对码输错太多次，这次分享已作废"))
		}
		return nil, m, fmt.Errorf(i18n.T("配对码不对（还能试 %s 次）"), left)
	default:
		return nil, m, errors.New(i18n.T("对方的分享已结束"))
	}
	sealed, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, m, err
	}
	plain, err := open(key, sealed)
	if err != nil {
		return nil, m, ErrWrongCode
	}
	return plain, m, nil
}

// ---- crypto ----

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func deriveKey(code, secret string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, code+"|"+secret, salt, iterations, 32)
}

// proof shows the server that the key is known, without sending it.
func proof(key []byte, id string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("nextbox-share|" + id))
	return m.Sum(nil)
}

func seal(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func open(key, sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, ErrWrongCode
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

// ---- addresses ----

// LocalAddrs are this device's private IPv4 addresses, the likely LAN first.
func LocalAddrs() []string {
	var lan, other []string
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		virtual := strings.Contains(name, "tun") || strings.Contains(name, "nextbox") || strings.Contains(name, "vethernet") ||
			strings.Contains(name, "virtual") || strings.Contains(name, "vmware") || strings.Contains(name, "vbox") || strings.Contains(name, "wsl")
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			// the ranges TUN adapters use
			if ip4 := ip.To4(); ip4[0] == 172 && ip4[1] == 19 || ip4[0] == 198 && ip4[1] == 18 {
				virtual = true
			}
			if virtual {
				other = append(other, ip.String())
			} else {
				lan = append(lan, ip.String())
			}
		}
	}
	return append(lan, other...)
}

// localNets are the private IPv4 networks this device is in, the likely LAN
// first (as LocalAddrs orders its addresses); the ranges of TUN adapters
// are left out.
func localNets() []*net.IPNet {
	var lan, other []*net.IPNet
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		if strings.Contains(name, "tun") || strings.Contains(name, "nextbox") {
			continue
		}
		virtual := strings.Contains(name, "vethernet") || strings.Contains(name, "virtual") || strings.Contains(name, "vmware") ||
			strings.Contains(name, "vbox") || strings.Contains(name, "wsl")
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := n.IP.To4()
			if ip4 == nil || !n.IP.IsPrivate() || ip4[0] == 172 && ip4[1] == 19 || ip4[0] == 198 && ip4[1] == 18 {
				continue
			}
			c := &net.IPNet{IP: ip4, Mask: n.Mask}
			if len(c.Mask) == 16 {
				c.Mask = c.Mask[12:]
			}
			if virtual {
				other = append(other, c)
			} else {
				lan = append(lan, c)
			}
		}
	}
	return append(lan, other...)
}

// broadcastAddrs are the directed broadcast addresses of the IPv4 networks.
func broadcastAddrs() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil {
				continue
			}
			ip, mask := n.IP.To4(), net.IP(n.Mask).To4()
			if mask == nil {
				continue
			}
			b := make(net.IP, 4)
			for i := range b {
				b[i] = ip[i] | ^mask[i]
			}
			out = append(out, b.String())
		}
	}
	return out
}

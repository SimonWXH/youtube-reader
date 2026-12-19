package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

// One-time LAN pairing between the Mac and the Android client. The QR payload
// carries only the ephemeral address, a 128-bit token and the 6-digit code; the
// WeRead cookie never leaves the Mac unencrypted. Every session owns one
// listener that closes as soon as the code is claimed, revoked, expired or the
// UI closes the panel, and the cookie, token and code are wiped from memory
// when that happens.
const (
	// WereadPairTTL is the approved default lifetime of a pairing code.
	WereadPairTTL = 120 * time.Second
	// WereadPairCodeLength is the number of decimal digits shown on screen.
	WereadPairCodeLength = 6
	// WereadPairTokenBytes is the 128-bit one-time session token.
	WereadPairTokenBytes = 16
	// WereadPairMaxFailures revokes a session after this many wrong codes.
	WereadPairMaxFailures = 5
	// WereadPairMaxBodyBytes bounds the claim request body.
	WereadPairMaxBodyBytes = 4 << 10
	// WereadPairAlgorithm names the authenticated encryption of the cookie.
	WereadPairAlgorithm = "AES-256-GCM"
	// WereadPairPayloadScheme and WereadPairPayloadVersion prefix the QR payload.
	WereadPairPayloadScheme  = "folio-pair"
	WereadPairPayloadVersion = "v1"
	// WereadPairServiceType is the Bonjour/NSD service advertised while waiting.
	WereadPairServiceType = "_folio-pair._tcp"
	// WereadPairInfoPath and WereadPairClaimPath are the only LAN endpoints.
	WereadPairInfoPath  = "/pair/info"
	WereadPairClaimPath = "/pair/claim"

	wereadPairHKDFInfo     = "folio-pair-v1 aes-256-gcm"
	wereadPairSaltBytes    = 16
	wereadPairIVBytes      = 12
	wereadPairPubBytes     = 32
	wereadPairNonceMaxLen  = 128
	wereadPairCloseGrace   = 200 * time.Millisecond
	wereadPairReadTimeout  = 5 * time.Second
	wereadPairWriteTimeout = 5 * time.Second
)

// WereadPairStatus is the pairing session state the Mac UI renders.
type WereadPairStatus string

const (
	WereadPairWaiting WereadPairStatus = "waiting"
	WereadPairPairing WereadPairStatus = "pairing"
	WereadPairSuccess WereadPairStatus = "success"
	WereadPairExpired WereadPairStatus = "expired"
	WereadPairRevoked WereadPairStatus = "revoked"
	WereadPairClosed  WereadPairStatus = "closed"
)

// WereadPairOptions tunes a session. Zero values pick the production defaults.
type WereadPairOptions struct {
	// TTL is the code lifetime; <= 0 uses WereadPairTTL.
	TTL time.Duration
	// Now is the clock used for expiry checks; nil uses time.Now.
	Now func() time.Time
	// Addresses overrides the IPv4 host candidates shown in the QR payload.
	// Nil enumerates private IPv4 addresses from the machine's interfaces.
	Addresses []string
	// CloseGrace is how long the listener answers 410 for replays after a
	// successful claim before it is closed; <= 0 uses 200ms.
	CloseGrace time.Duration
	// DisableMDNS skips Bonjour/NSD advertisement (tests).
	DisableMDNS bool
}

// WereadPairSession is one ephemeral pairing session bound to one listener.
type WereadPairSession struct {
	mu sync.Mutex

	token     string
	code      string
	cookie    string
	expiresAt time.Time
	ttl       time.Duration
	now       func() time.Time
	grace     time.Duration

	failures       int
	consumed       bool
	revoked        bool
	expired        bool
	closed         bool
	claimInFlight  bool
	status         WereadPairStatus
	closeScheduled bool

	listener  net.Listener
	server    *http.Server
	mdns      *zeroconf.Server
	addresses []string
	selected  int

	timer     *time.Timer
	done      chan struct{}
	closeOnce sync.Once
	onChange  func()
}

// StartWereadPair opens a loopback-and-LAN ephemeral HTTP listener on
// 0.0.0.0:<random> for one cookie. An empty cookie is refused so a signed-out
// Mac never starts a listener. The returned session must be closed when the
// pairing panel goes away.
func StartWereadPair(cookie string, opts WereadPairOptions) (*WereadPairSession, error) {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return nil, errors.New("pairing requires a saved cookie")
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = WereadPairTTL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	grace := opts.CloseGrace
	if grace <= 0 {
		grace = wereadPairCloseGrace
	}
	token, err := wereadPairRandomToken()
	if err != nil {
		return nil, err
	}
	code, err := wereadPairRandomCode()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return nil, errors.New("cannot open a local pairing port")
	}
	port := ln.Addr().(*net.TCPAddr).Port
	hosts := opts.Addresses
	if hosts == nil {
		hosts = wereadPairLocalAddresses()
	}
	addresses := make([]string, 0, len(hosts))
	seen := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" || seen[host] || net.ParseIP(host) == nil || net.ParseIP(host).To4() == nil {
			continue
		}
		seen[host] = true
		addresses = append(addresses, net.JoinHostPort(host, itoa(port)))
	}
	if len(addresses) == 0 {
		addresses = []string{net.JoinHostPort("127.0.0.1", itoa(port))}
	}
	s := &WereadPairSession{
		token:     token,
		code:      code,
		cookie:    cookie,
		expiresAt: now().Add(ttl),
		ttl:       ttl,
		now:       now,
		grace:     grace,
		status:    WereadPairWaiting,
		listener:  ln,
		addresses: addresses,
		done:      make(chan struct{}),
	}
	s.server = &http.Server{
		Handler:           http.HandlerFunc(s.serveHTTP),
		ReadHeaderTimeout: wereadPairReadTimeout,
		ReadTimeout:       wereadPairReadTimeout,
		WriteTimeout:      wereadPairWriteTimeout,
	}
	go func() {
		_ = s.server.Serve(ln)
	}()
	s.timer = time.AfterFunc(ttl, s.expireNow)
	if !opts.DisableMDNS {
		if server, err := zeroconf.Register("folio-pair", WereadPairServiceType, "local.", port, []string{"app=folio", "version=1"}, nil); err == nil {
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				server.Shutdown()
			} else {
				s.mdns = server
				s.mu.Unlock()
			}
		}
	}
	return s, nil
}

// itoa avoids importing strconv only for one small positive integer.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// SetOnChange registers a callback fired when the session state changes from
// a network request or the expiry timer. It must not block.
func (s *WereadPairSession) SetOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// Done is closed once Close has finished.
func (s *WereadPairSession) Done() <-chan struct{} {
	return s.done
}

// Status reports the UI state. A closed session keeps its terminal reason
// (success, expired, revoked) so the panel can render it.
func (s *WereadPairSession) Status() WereadPairStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		if s.status == "" {
			return WereadPairClosed
		}
		return s.status
	}
	if s.revoked {
		return WereadPairRevoked
	}
	if s.consumed {
		return WereadPairSuccess
	}
	if s.expired {
		return WereadPairExpired
	}
	if !s.now().Before(s.expiresAt) {
		// Latch the expiry so a later Close keeps the terminal reason and the
		// UI can keep rendering the expired card.
		s.expired = true
		s.status = WereadPairExpired
		return WereadPairExpired
	}
	if s.claimInFlight {
		return WereadPairPairing
	}
	return WereadPairWaiting
}

// TTL returns the lifetime this session was created with.
func (s *WereadPairSession) TTL() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ttl
}

// ExpiresAt returns the moment the code stops being valid.
func (s *WereadPairSession) ExpiresAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expiresAt
}

// Remaining returns how long the code is still valid at now, clamped at zero.
func (s *WereadPairSession) Remaining(now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.consumed || s.revoked || s.expired {
		return 0
	}
	d := s.expiresAt.Sub(now)
	if d < 0 {
		return 0
	}
	return d
}

// Code returns the 6-digit pairing code while the session is live; it is
// empty once the session closed and its memory was wiped.
func (s *WereadPairSession) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || s.closed || s.consumed || s.revoked || s.expired || !s.now().Before(s.expiresAt) {
		return ""
	}
	return s.code
}

// Address returns the selected "ip:port" the QR payload points at.
func (s *WereadPairSession) Address() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.addresses) == 0 || s.selected < 0 || s.selected >= len(s.addresses) {
		return ""
	}
	return s.addresses[s.selected]
}

// Addresses lists every candidate "ip:port" in preference order.
func (s *WereadPairSession) Addresses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.addresses...)
}

// SelectAddress switches which local address the QR payload advertises. The
// listener already accepts connections on every interface.
func (s *WereadPairSession) SelectAddress(addr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, candidate := range s.addresses {
		if candidate == addr {
			s.selected = i
			return true
		}
	}
	return false
}

// Payload builds the folio-pair://v1 QR/barcode string. It carries only the
// address, one-time token, 6-digit code and expiry, never the cookie.
func (s *WereadPairSession) Payload() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == "" || s.code == "" || s.closed || s.consumed || s.revoked || s.expired || !s.now().Before(s.expiresAt) {
		return ""
	}
	addr := ""
	if s.selected >= 0 && s.selected < len(s.addresses) {
		addr = s.addresses[s.selected]
	}
	if addr == "" {
		return ""
	}
	return WereadPairPayload(addr, s.token, s.code, s.expiresAt.Unix())
}

// WereadPairPayload formats the QR payload for an address, token, code and
// expiry (unix seconds).
func WereadPairPayload(addr, token, code string, expiresUnix int64) string {
	return "folio-pair://v1?addr=" + addr + "&id=" + token + "&code=" + code + "&exp=" + int64String(expiresUnix)
}

func int64String(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Close stops the listener, the expiry timer and mDNS advertisement, and wipes
// the cookie, token and code from the session. It is safe to call repeatedly.
func (s *WereadPairSession) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.wipeLocked()
		s.closed = true
		switch s.status {
		case WereadPairSuccess, WereadPairExpired, WereadPairRevoked:
		default:
			s.status = WereadPairClosed
		}
		srv := s.server
		ln := s.listener
		timer := s.timer
		mdns := s.mdns
		s.mdns = nil
		notify := s.onChange
		s.mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		if mdns != nil {
			mdns.Shutdown()
		}
		if ln != nil {
			_ = ln.Close()
		}
		if srv != nil {
			// srv.Close also closes the listener; ln was closed first so an
			// already-closed error here is expected and not a failure.
			if cerr := srv.Close(); cerr != nil && !errors.Is(cerr, net.ErrClosed) {
				err = cerr
			}
		}
		close(s.done)
		if notify != nil {
			notify()
		}
	})
	return err
}

// wipeLocked clears the secret material. Caller holds s.mu.
func (s *WereadPairSession) wipeLocked() {
	s.cookie = ""
	s.token = ""
	s.code = ""
}

func (s *WereadPairSession) markExpired() {
	s.mu.Lock()
	if s.closed || s.consumed || s.revoked || s.expired {
		s.mu.Unlock()
		return
	}
	s.expired = true
	s.status = WereadPairExpired
	s.mu.Unlock()
}

func (s *WereadPairSession) expireNow() {
	s.markExpired()
	_ = s.Close()
}

func (s *WereadPairSession) scheduleClose() {
	s.mu.Lock()
	if s.closeScheduled || s.closed {
		s.mu.Unlock()
		return
	}
	s.closeScheduled = true
	grace := s.grace
	s.mu.Unlock()
	time.AfterFunc(grace, func() {
		_ = s.Close()
	})
}

func (s *WereadPairSession) notifyChange(fn func()) {
	if fn != nil {
		fn()
	}
}

func writePairJSON(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Connection", "close")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (s *WereadPairSession) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.URL.Path {
	case WereadPairInfoPath:
		if r.Method != http.MethodGet {
			writePairJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method_not_allowed"})
			return
		}
		s.handleInfo(w)
	case WereadPairClaimPath:
		if r.Method != http.MethodPost {
			writePairJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method_not_allowed"})
			return
		}
		s.handleClaim(w, r)
	default:
		writePairJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not_found"})
	}
}

func (s *WereadPairSession) handleInfo(w http.ResponseWriter) {
	s.mu.Lock()
	if s.expired || !s.now().Before(s.expiresAt) {
		s.mu.Unlock()
		s.markExpired()
		writePairJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "gone"})
		s.scheduleClose()
		return
	}
	if s.closed || s.consumed || s.revoked {
		s.mu.Unlock()
		writePairJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "gone"})
		return
	}
	expires := s.expiresAt.Unix()
	s.mu.Unlock()
	writePairJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"app":       "folio",
		"version":   1,
		"expiresAt": expires,
		"device":    "Mac",
		"loggedIn":  true,
	})
}

type wereadPairClaimRequest struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Nonce string `json:"nonce"`
	// Pub is the client's ephemeral X25519 public key (raw URL-safe base64).
	// It is required on the manual-entry path, where no session token exists,
	// so a passive sniffer cannot brute-force the 6-digit code offline.
	Pub string `json:"pub"`
}

func (s *WereadPairSession) handleClaim(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, WereadPairMaxBodyBytes+1))
	if err != nil || len(body) == 0 || len(body) > WereadPairMaxBodyBytes {
		writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	var req wereadPairClaimRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	if (req.ID != "" && !validWereadPairToken(req.ID)) || !validWereadPairCode(req.Code) || len(req.Nonce) > wereadPairNonceMaxLen || strings.ContainsAny(req.Nonce, "\r\n") {
		writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	manual := req.ID == ""
	var clientPub *ecdh.PublicKey
	if manual {
		pub, pubErr := decodeWereadPairPublicKey(req.Pub)
		if pubErr != nil {
			writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
			return
		}
		clientPub = pub
	} else if req.Pub != "" {
		writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
		return
	}

	s.mu.Lock()
	if s.expired || !s.now().Before(s.expiresAt) {
		s.mu.Unlock()
		s.markExpired()
		writePairJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "gone"})
		s.scheduleClose()
		return
	}
	if s.closed || s.consumed || s.revoked {
		s.mu.Unlock()
		writePairJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "gone"})
		return
	}
	// An empty id is the manual-entry path: the listener identifies the single
	// session, and the code plus attempt limit guard the online path.
	if !manual && subtle.ConstantTimeCompare([]byte(req.ID), []byte(s.token)) != 1 {
		s.mu.Unlock()
		writePairJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "gone"})
		return
	}
	s.claimInFlight = true
	notify := s.onChange
	s.mu.Unlock()
	s.notifyChange(notify)

	if subtle.ConstantTimeCompare([]byte(req.Code), []byte(s.code)) != 1 {
		s.mu.Lock()
		s.claimInFlight = false
		s.failures++
		revoked := s.failures >= WereadPairMaxFailures
		left := WereadPairMaxFailures - s.failures
		if left < 0 {
			left = 0
		}
		if revoked {
			s.revoked = true
			s.status = WereadPairRevoked
		}
		notify = s.onChange
		s.mu.Unlock()
		if revoked {
			writePairJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many_attempts"})
			s.scheduleClose()
			s.notifyChange(notify)
			return
		}
		writePairJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "wrong_code", "attemptsLeft": left})
		s.notifyChange(notify)
		return
	}

	var serverPubB64 string
	var shared []byte
	if manual {
		// Fresh X25519 key agreement per claim: the 6-digit code alone is not
		// enough to derive the AES key, so a passive LAN sniffer cannot brute
		// force captured ciphertext offline.
		serverPriv, keyErr := ecdh.X25519().GenerateKey(rand.Reader)
		if keyErr != nil {
			s.mu.Lock()
			s.claimInFlight = false
			s.mu.Unlock()
			writePairJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "server_error"})
			return
		}
		shared, keyErr = serverPriv.ECDH(clientPub)
		if keyErr != nil {
			s.mu.Lock()
			s.claimInFlight = false
			s.mu.Unlock()
			writePairJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad_request"})
			return
		}
		serverPubB64 = base64.RawURLEncoding.EncodeToString(serverPriv.PublicKey().Bytes())
	}

	s.mu.Lock()
	cookie, code, token := s.cookie, s.code, s.token
	if manual {
		token = ""
	}
	var saltB64, ivB64, ctB64 string
	var sealErr error
	if manual {
		saltB64, ivB64, ctB64, sealErr = wereadPairSealWithShared(cookie, code, token, shared)
	} else {
		saltB64, ivB64, ctB64, sealErr = wereadPairSeal(cookie, code, token)
	}
	if sealErr == nil {
		// Success consumes the session before the response leaves: any replay
		// is rejected as gone and the listener closes once the reply is sent.
		s.consumed = true
		s.claimInFlight = false
		s.status = WereadPairSuccess
		s.cookie = ""
	}
	s.mu.Unlock()
	if sealErr != nil {
		writePairJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "server_error"})
		return
	}
	resp := map[string]any{
		"ok":   true,
		"alg":  WereadPairAlgorithm,
		"salt": saltB64,
		"iv":   ivB64,
		"ct":   ctB64,
	}
	if serverPubB64 != "" {
		resp["spub"] = serverPubB64
	}
	writePairJSON(w, http.StatusOK, resp)
	s.scheduleClose()
}

// OpenWereadPairClaim decrypts a scanned-payload claim response with the code
// and one-time token the QR payload carried. Errors never include the
// ciphertext, code, token or cookie.
func OpenWereadPairClaim(alg, saltB64, ivB64, ctB64, code, token string) (string, error) {
	return openWereadPairCipher(alg, saltB64, ivB64, ctB64, []byte(token), func(salt []byte) ([]byte, error) {
		return wereadPairDeriveKey(code, token, nil, salt)
	})
}

// openWereadPairManualClaim decrypts a manual-entry claim response using the
// client's ephemeral X25519 private key and the server public key from spub.
func openWereadPairManualClaim(alg, saltB64, ivB64, ctB64, code string, clientPriv *ecdh.PrivateKey, serverPubB64 string) (string, error) {
	if clientPriv == nil {
		return "", errors.New("invalid pairing key")
	}
	serverPub, err := decodeWereadPairPublicKey(serverPubB64)
	if err != nil {
		return "", errors.New("invalid pairing public key")
	}
	shared, err := clientPriv.ECDH(serverPub)
	if err != nil {
		return "", errors.New("invalid pairing key exchange")
	}
	return openWereadPairCipher(alg, saltB64, ivB64, ctB64, nil, func(salt []byte) ([]byte, error) {
		return wereadPairDeriveKey(code, "", shared, salt)
	})
}

func openWereadPairCipher(alg, saltB64, ivB64, ctB64 string, aad []byte, derive func(salt []byte) ([]byte, error)) (string, error) {
	if alg != WereadPairAlgorithm {
		return "", errors.New("unsupported pairing algorithm")
	}
	enc := base64.RawURLEncoding
	salt, err := enc.DecodeString(saltB64)
	if err != nil || len(salt) != wereadPairSaltBytes {
		return "", errors.New("invalid pairing salt")
	}
	iv, err := enc.DecodeString(ivB64)
	if err != nil || len(iv) != wereadPairIVBytes {
		return "", errors.New("invalid pairing iv")
	}
	ct, err := enc.DecodeString(ctB64)
	if err != nil || len(ct) == 0 {
		return "", errors.New("invalid pairing ciphertext")
	}
	key, err := derive(salt)
	if err != nil {
		return "", errors.New("invalid pairing key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", errors.New("invalid pairing key")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", errors.New("invalid pairing key")
	}
	plain, err := gcm.Open(nil, iv, ct, aad)
	if err != nil {
		return "", errors.New("pairing payload could not be decrypted")
	}
	return string(plain), nil
}

func decodeWereadPairPublicKey(raw string) (*ecdh.PublicKey, error) {
	bytes, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(bytes) != wereadPairPubBytes {
		return nil, errors.New("invalid pairing public key")
	}
	return ecdh.X25519().NewPublicKey(bytes)
}

func wereadPairSeal(cookie, code, token string) (saltB64, ivB64, ctB64 string, err error) {
	return wereadPairSealWithShared(cookie, code, token, nil)
}

func wereadPairSealWithShared(cookie, code, token string, shared []byte) (saltB64, ivB64, ctB64 string, err error) {
	salt := make([]byte, wereadPairSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", "", "", errors.New("cannot generate pairing salt")
	}
	iv := make([]byte, wereadPairIVBytes)
	if _, err := rand.Read(iv); err != nil {
		return "", "", "", errors.New("cannot generate pairing iv")
	}
	key, err := wereadPairDeriveKey(code, token, shared, salt)
	if err != nil {
		return "", "", "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", "", errors.New("cannot initialize pairing cipher")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", "", errors.New("cannot initialize pairing cipher")
	}
	// The token is the additional authenticated data, so a ciphertext cannot
	// be replayed into another session. Manual claims have no token and rely
	// on the ephemeral key agreement instead.
	var aad []byte
	if shared == nil {
		aad = []byte(token)
	}
	ct := gcm.Seal(nil, iv, []byte(cookie), aad)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(ct), nil
}

func wereadPairDeriveKey(code, token string, shared []byte, salt []byte) ([]byte, error) {
	material := code + ":" + token
	if len(shared) > 0 {
		material = code + ":" + base64.RawURLEncoding.EncodeToString(shared)
	}
	key, err := hkdf.Key(sha256.New, []byte(material), salt, wereadPairHKDFInfo, 32)
	if err != nil {
		return nil, errors.New("cannot derive pairing key")
	}
	return key, nil
}

func wereadPairRandomToken() (string, error) {
	b := make([]byte, WereadPairTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", errors.New("cannot generate pairing token")
	}
	return hex.EncodeToString(b), nil
}

func wereadPairRandomCode() (string, error) {
	limit := big.NewInt(1000000)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", errors.New("cannot generate pairing code")
	}
	raw := n.Int64()
	var digits [WereadPairCodeLength]byte
	for i := len(digits) - 1; i >= 0; i-- {
		digits[i] = byte('0' + raw%10)
		raw /= 10
	}
	return string(digits[:]), nil
}

func validWereadPairToken(id string) bool {
	if len(id) != WereadPairTokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func validWereadPairCode(code string) bool {
	if len(code) != WereadPairCodeLength {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

// wereadPairSkipInterface filters interfaces that are tunnels, virtual
// bridges or peer-to-peer links, which a phone on the same Wi-Fi cannot reach.
func wereadPairSkipInterface(name string) bool {
	for _, prefix := range []string{"utun", "awdl", "llw", "bridge", "docker", "vmenet", "vmnet", "anpi", "ap", "gif", "stf"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// wereadPairIPCandidate is one interface IPv4 address with its preference.
type wereadPairIPCandidate struct {
	IP      string
	Private bool
	Order   int
}

// wereadPairOrderAddresses deduplicates candidates and orders private LAN
// addresses first, keeping interface order within each group.
func wereadPairOrderAddresses(found []wereadPairIPCandidate) []string {
	seen := make(map[string]bool, len(found))
	unique := make([]wereadPairIPCandidate, 0, len(found))
	for _, c := range found {
		if c.IP == "" || seen[c.IP] {
			continue
		}
		seen[c.IP] = true
		unique = append(unique, c)
	}
	sort.SliceStable(unique, func(i, j int) bool {
		if unique[i].Private != unique[j].Private {
			return unique[i].Private
		}
		return unique[i].Order < unique[j].Order
	})
	out := make([]string, 0, len(unique))
	for _, c := range unique {
		out = append(out, c.IP)
	}
	return out
}

// wereadPairLocalAddresses lists candidate IPv4 host addresses, private LAN
// addresses first, in interface order, without duplicates. Loopback and
// link-local addresses are excluded because a phone cannot use them.
func wereadPairLocalAddresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var found []wereadPairIPCandidate
	for order, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || wereadPairSkipInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
				continue
			}
			found = append(found, wereadPairIPCandidate{IP: ip4.String(), Private: ip4.IsPrivate(), Order: order})
		}
	}
	return wereadPairOrderAddresses(found)
}

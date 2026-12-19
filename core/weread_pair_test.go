package core

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Fake cookie values only: no real session material may enter fixtures.
const (
	pairTestCookie     = "session=fake-pair-cookie; demo-vid=1001; demo-skey=demo-skey-1; demo-refresh=demo-refresh-1"
	pairTestVectorCode = "839204"
	pairTestVectorTok  = "aaaaaaaabbbbbbbbccccccccdddddddd"
	pairTestVectorData = "session=fake-vector-cookie; demo-vid=2002; demo-skey=demo-skey-2"
)

type pairTestPayload struct {
	addr string
	id   string
	code string
	exp  int64
}

func parsePairTestPayload(t *testing.T, raw string) pairTestPayload {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("payload %q did not parse: %v", raw, err)
	}
	if u.Scheme != WereadPairPayloadScheme || u.Host != WereadPairPayloadVersion {
		t.Fatalf("payload prefix = %q://%q, want folio-pair://v1", u.Scheme, u.Host)
	}
	q := u.Query()
	var exp int64
	if _, err := fmt.Sscanf(q.Get("exp"), "%d", &exp); err != nil {
		t.Fatalf("payload exp %q is not a number", q.Get("exp"))
	}
	return pairTestPayload{addr: q.Get("addr"), id: q.Get("id"), code: q.Get("code"), exp: exp}
}

func pairTestClaim(t *testing.T, addr, id, code string) (int, map[string]any, string) {
	t.Helper()
	body := fmt.Sprintf(`{"id":%q,"code":%q,"nonce":"test-nonce"}`, id, code)
	resp, err := http.Post("http://"+addr+WereadPairClaimPath, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("claim request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed, string(raw)
}

func pairTestWaitDone(t *testing.T, s *WereadPairSession) {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("pairing session did not close in time")
	}
}

func TestWereadPairDefaultTTLAndPayload(t *testing.T) {
	if WereadPairTTL != 120*time.Second {
		t.Fatalf("WereadPairTTL = %v, want 120s", WereadPairTTL)
	}
	start := time.Unix(1700000000, 0)
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Now:         func() time.Time { return start },
		Addresses:   []string{"192.168.1.24", "10.0.0.5"},
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatalf("StartWereadPair: %v", err)
	}
	defer sess.Close()
	if sess.TTL() != 120*time.Second {
		t.Fatalf("session TTL = %v, want 120s", sess.TTL())
	}
	if got := sess.ExpiresAt(); !got.Equal(start.Add(120 * time.Second)) {
		t.Fatalf("expiresAt = %v, want %v", got, start.Add(120*time.Second))
	}
	if got := sess.Address(); got != sess.Addresses()[0] {
		t.Fatalf("default address = %q, want first candidate %q", got, sess.Addresses()[0])
	}
	payload := sess.Payload()
	parsed := parsePairTestPayload(t, payload)
	if !strings.HasPrefix(parsed.addr, "192.168.1.24:") {
		t.Fatalf("payload addr = %q, want 192.168.1.24:<port>", parsed.addr)
	}
	if len(parsed.id) != 32 {
		t.Fatalf("token length = %d, want 32 hex chars", len(parsed.id))
	}
	if len(parsed.code) != 6 || !validWereadPairCode(parsed.code) {
		t.Fatalf("code = %q, want 6 digits", parsed.code)
	}
	if parsed.exp != start.Add(120*time.Second).Unix() {
		t.Fatalf("payload exp = %d, want %d", parsed.exp, start.Add(120*time.Second).Unix())
	}
	if strings.Contains(payload, "wr_skey") || strings.Contains(payload, "demo-skey") || strings.Contains(payload, "fake-pair-cookie") {
		t.Fatalf("QR payload leaked cookie material: %q", payload)
	}
	// Switching the selected interface changes only the advertised address.
	second := sess.Addresses()[1]
	if !sess.SelectAddress(second) {
		t.Fatalf("SelectAddress(%q) refused", second)
	}
	if got := parsePairTestPayload(t, sess.Payload()).addr; !strings.HasPrefix(got, "10.0.0.5:") {
		t.Fatalf("payload addr after switch = %q, want 10.0.0.5:<port>", got)
	}
}

func TestWereadPairClaimSuccessReplayGoneAndListenerCloses(t *testing.T) {
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		CloseGrace:  600 * time.Millisecond,
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatalf("StartWereadPair: %v", err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())

	infoResp, err := http.Get("http://" + parsed.addr + WereadPairInfoPath)
	if err != nil {
		t.Fatalf("info request failed: %v", err)
	}
	infoRaw, _ := io.ReadAll(infoResp.Body)
	infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("info status = %d, want 200", infoResp.StatusCode)
	}
	if strings.Contains(string(infoRaw), "wr_skey") || strings.Contains(string(infoRaw), "demo-skey") || strings.Contains(string(infoRaw), "fake-pair-cookie") {
		t.Fatalf("info response leaked cookie: %s", infoRaw)
	}
	var info map[string]any
	if err := json.Unmarshal(infoRaw, &info); err != nil {
		t.Fatalf("info JSON: %v", err)
	}
	if info["ok"] != true || info["app"] != "folio" || info["version"] != float64(1) || info["device"] != "Mac" || info["loggedIn"] != true {
		t.Fatalf("info = %v", info)
	}
	if int64(info["expiresAt"].(float64)) != sess.ExpiresAt().Unix() {
		t.Fatalf("info expiresAt = %v, want %d", info["expiresAt"], sess.ExpiresAt().Unix())
	}

	status, claim, raw := pairTestClaim(t, parsed.addr, parsed.id, parsed.code)
	if status != http.StatusOK {
		t.Fatalf("claim status = %d, body=%s", status, raw)
	}
	if claim["ok"] != true || claim["alg"] != WereadPairAlgorithm {
		t.Fatalf("claim = %v", claim)
	}
	cookie, err := OpenWereadPairClaim(
		claim["alg"].(string),
		claim["salt"].(string),
		claim["iv"].(string),
		claim["ct"].(string),
		parsed.code,
		parsed.id,
	)
	if err != nil {
		t.Fatalf("OpenWereadPairClaim: %v", err)
	}
	if cookie != pairTestCookie {
		t.Fatalf("decrypted cookie does not match the original")
	}
	if strings.Contains(raw, "wr_skey") || strings.Contains(raw, "demo-skey") || strings.Contains(raw, "fake-pair-cookie") {
		t.Fatalf("claim response leaked cookie plaintext: %s", raw)
	}

	// The session is consumed before the response leaves: a replay gets 410
	// while the listener is still in its short close grace.
	replayStatus, replay, replayRaw := pairTestClaim(t, parsed.addr, parsed.id, parsed.code)
	if replayStatus != http.StatusGone {
		t.Fatalf("replay status = %d, want 410; body=%s", replayStatus, replayRaw)
	}
	if replay["ok"] != false {
		t.Fatalf("replay body = %s, want ok=false", replayRaw)
	}
	if sess.Status() != WereadPairSuccess {
		t.Fatalf("status after claim = %q, want success", sess.Status())
	}
	if sess.Payload() != "" {
		t.Fatal("payload must be empty once consumed")
	}

	pairTestWaitDone(t, sess)
	if sess.Status() != WereadPairSuccess {
		t.Fatalf("terminal status = %q, want success", sess.Status())
	}
	if conn, err := net.DialTimeout("tcp", parsed.addr, 200*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("listener still accepted connections after claim")
	}
	if sess.Code() != "" {
		t.Fatal("code must be wiped after close")
	}
	sess.mu.Lock()
	token, code, cookieLeft := sess.token, sess.code, sess.cookie
	sess.mu.Unlock()
	if token != "" || code != "" || cookieLeft != "" {
		t.Fatalf("secrets kept after success: token=%d code=%d cookie=%d", len(token), len(code), len(cookieLeft))
	}
}

func TestWereadPairWrongCodeRevokesAfterFiveAttempts(t *testing.T) {
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		CloseGrace:  500 * time.Millisecond,
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatalf("StartWereadPair: %v", err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())
	wrong := "000000"
	if wrong == parsed.code {
		wrong = "111111"
	}
	for attempt := 1; attempt <= 4; attempt++ {
		status, body, raw := pairTestClaim(t, parsed.addr, parsed.id, wrong)
		if status != http.StatusForbidden {
			t.Fatalf("attempt %d status = %d, want 403; body=%s", attempt, status, raw)
		}
		if int(body["attemptsLeft"].(float64)) != 5-attempt {
			t.Fatalf("attempt %d attemptsLeft = %v, want %d", attempt, body["attemptsLeft"], 5-attempt)
		}
		if sess.Status() != WereadPairWaiting {
			t.Fatalf("status after attempt %d = %q, want waiting", attempt, sess.Status())
		}
	}
	status, _, raw := pairTestClaim(t, parsed.addr, parsed.id, wrong)
	if status != http.StatusTooManyRequests {
		t.Fatalf("fifth failure status = %d, want 429; body=%s", status, raw)
	}
	if sess.Status() != WereadPairRevoked {
		t.Fatalf("status after five failures = %q, want revoked", sess.Status())
	}
	// Even the correct code is refused once the session is revoked.
	status, _, raw = pairTestClaim(t, parsed.addr, parsed.id, parsed.code)
	if status != http.StatusGone {
		t.Fatalf("correct code after revoke = %d, want 410; body=%s", status, raw)
	}
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("revoked session must not expose payload or code")
	}
	pairTestWaitDone(t, sess)
	if conn, err := net.DialTimeout("tcp", parsed.addr, 200*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("listener still accepted connections after revoke")
	}
}

func TestWereadPairExpiryReturnsGone(t *testing.T) {
	clock := time.Unix(1700000100, 0)
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Now:         func() time.Time { return clock },
		Addresses:   []string{"127.0.0.1"},
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatalf("StartWereadPair: %v", err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())

	clock = clock.Add(119 * time.Second)
	if got := sess.Status(); got != WereadPairWaiting {
		t.Fatalf("status at 119s = %q, want waiting", got)
	}
	if got := sess.Remaining(clock); got != time.Second {
		t.Fatalf("remaining at 119s = %v, want 1s", got)
	}
	infoResp, err := http.Get("http://" + parsed.addr + WereadPairInfoPath)
	if err != nil {
		t.Fatalf("info before expiry: %v", err)
	}
	infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("info before expiry = %d, want 200", infoResp.StatusCode)
	}

	clock = clock.Add(2 * time.Second)
	if got := sess.Status(); got != WereadPairExpired {
		t.Fatalf("status after 120s = %q, want expired", got)
	}
	status, _, raw := pairTestClaim(t, parsed.addr, parsed.id, parsed.code)
	if status != http.StatusGone {
		t.Fatalf("claim after expiry = %d, want 410; body=%s", status, raw)
	}
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("expired session must not expose payload or code")
	}
	pairTestWaitDone(t, sess)
	sess.mu.Lock()
	token, code, cookie := sess.token, sess.code, sess.cookie
	sess.mu.Unlock()
	if token != "" || code != "" || cookie != "" {
		t.Fatalf("secrets kept after expiry: token=%d code=%d cookie=%d", len(token), len(code), len(cookie))
	}
	if sess.Status() != WereadPairExpired {
		t.Fatalf("terminal status = %q, want expired", sess.Status())
	}
}

func TestWereadPairBadRequestsAndUnknownToken(t *testing.T) {
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatalf("StartWereadPair: %v", err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())
	post := func(body string) (int, string) {
		resp, err := http.Post("http://"+parsed.addr+WereadPairClaimPath, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	if status, raw := post(`not json`); status != http.StatusBadRequest || strings.Contains(raw, "demo-skey") {
		t.Fatalf("malformed JSON = %d %s, want 400 without cookie", status, raw)
	}
	if status, raw := post(`{"id":"short","code":"123456"}`); status != http.StatusBadRequest {
		t.Fatalf("short id = %d %s, want 400", status, raw)
	}
	if status, raw := post(fmt.Sprintf(`{"id":%q,"code":"12ab56"}`, parsed.id)); status != http.StatusBadRequest {
		t.Fatalf("non-numeric code = %d %s, want 400", status, raw)
	}
	if status, _ := post(`{"id":"` + parsed.id + `","code":"` + parsed.code + `","nonce":"` + strings.Repeat("a", 4096) + `"}`); status != http.StatusBadRequest {
		t.Fatalf("oversize body = %d, want 400", status)
	}
	unknown := strings.Repeat("0", 32)
	if unknown == parsed.id {
		unknown = strings.Repeat("1", 32)
	}
	if status, raw := post(fmt.Sprintf(`{"id":%q,"code":%q}`, unknown, parsed.code)); status != http.StatusGone {
		t.Fatalf("unknown token = %d %s, want 410", status, raw)
	}
	// Unknown tokens do not count toward the wrong-code limit.
	if sess.Status() != WereadPairWaiting {
		t.Fatalf("status after bad requests = %q, want waiting", sess.Status())
	}
	// Unknown paths and wrong methods are refused without touching the session.
	resp, err := http.Post("http://"+parsed.addr+"/pair/other", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("unknown path: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown path = %d, want 404", resp.StatusCode)
	}
	infoResp, err := http.Post("http://"+parsed.addr+WereadPairInfoPath, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST info: %v", err)
	}
	infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST info = %d, want 405", infoResp.StatusCode)
	}
}

// testHKDF is an independent RFC 5869 HKDF-SHA256 so the test does not trust
// the same helper the server uses.
func testHKDF(secret, salt []byte, info string, length int) []byte {
	extract := hmac.New(sha256.New, salt)
	extract.Write(secret)
	prk := extract.Sum(nil)
	var out []byte
	var prev []byte
	for counter := byte(1); len(out) < length; counter++ {
		expand := hmac.New(sha256.New, prk)
		expand.Write(prev)
		expand.Write([]byte(info))
		expand.Write([]byte{counter})
		prev = expand.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length]
}

func TestWereadPairCryptoBindsCodeTokenAndRandomizes(t *testing.T) {
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	iv := []byte{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21}
	key := testHKDF([]byte(pairTestVectorCode+":"+pairTestVectorTok), salt, wereadPairHKDFInfo, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	ct := gcm.Seal(nil, iv, []byte(pairTestVectorData), []byte(pairTestVectorTok))
	enc := base64.RawURLEncoding
	plain, err := OpenWereadPairClaim("AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(ct), pairTestVectorCode, pairTestVectorTok)
	if err != nil {
		t.Fatalf("independent HKDF vector failed to decrypt: %v", err)
	}
	if plain != pairTestVectorData {
		t.Fatalf("decrypted = %q, want the vector cookie", plain)
	}
	// Wrong code, wrong token, tampered ciphertext and wrong algorithm all
	// fail with generic errors that never echo secret material.
	badToken := "ffffffffffffffffffffffffffffffff"
	cases := map[string][6]string{
		"wrong code":  {"AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(ct), "839205", pairTestVectorTok},
		"wrong token": {"AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(ct), pairTestVectorCode, badToken},
		"bad alg":     {"none", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(ct), pairTestVectorCode, pairTestVectorTok},
		"bad salt":    {"AES-256-GCM", "AAAA", enc.EncodeToString(iv), enc.EncodeToString(ct), pairTestVectorCode, pairTestVectorTok},
	}
	for name, args := range cases {
		_, err := OpenWereadPairClaim(args[0], args[1], args[2], args[3], args[4], args[5])
		if err == nil {
			t.Fatalf("%s unexpectedly decrypted", name)
		}
		for _, secret := range []string{"vector-skey", "vector-vid", pairTestVectorTok, pairTestVectorCode, "vector-cookie"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("%s error leaked %q: %v", name, secret, err)
			}
		}
	}
	tampered := append([]byte(nil), ct...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := OpenWereadPairClaim("AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(tampered), pairTestVectorCode, pairTestVectorTok); err == nil {
		t.Fatal("tampered ciphertext decrypted")
	}

	// Sealing twice uses fresh salt and IV: the same cookie never produces
	// the same ciphertext, and each still decrypts to the cookie.
	saltA, ivA, ctA, err := wereadPairSeal(pairTestVectorData, pairTestVectorCode, pairTestVectorTok)
	if err != nil {
		t.Fatal(err)
	}
	saltB, ivB, ctB, err := wereadPairSeal(pairTestVectorData, pairTestVectorCode, pairTestVectorTok)
	if err != nil {
		t.Fatal(err)
	}
	if saltA == saltB || ivA == ivB || ctA == ctB {
		t.Fatal("sealing reused a salt, IV or ciphertext")
	}
	if saltA == enc.EncodeToString(salt) || ivA == enc.EncodeToString(iv) || ctA == enc.EncodeToString(ct) {
		t.Fatal("sealing reused the fixed test vector material")
	}
	for _, parts := range [][3]string{{saltA, ivA, ctA}, {saltB, ivB, ctB}} {
		got, err := OpenWereadPairClaim("AES-256-GCM", parts[0], parts[1], parts[2], pairTestVectorCode, pairTestVectorTok)
		if err != nil || got != pairTestVectorData {
			t.Fatalf("round trip failed: got=%q err=%v", got, err)
		}
	}
}

func TestWereadPairErrorsNeverContainCookie(t *testing.T) {
	if _, err := StartWereadPair("   ", WereadPairOptions{DisableMDNS: true}); err == nil {
		t.Fatal("empty cookie must refuse to start")
	} else if strings.Contains(err.Error(), "demo-skey") {
		t.Fatalf("start error leaked cookie: %v", err)
	}
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())
	attempts := []string{"", "not json", `{"id":"x","code":"1"}`, fmt.Sprintf(`{"id":%q,"code":"000000"}`, parsed.id)}
	for _, body := range attempts {
		resp, err := http.Post("http://"+parsed.addr+WereadPairClaimPath, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		for _, secret := range []string{"demo-skey", "demo-vid", "demo-refresh", "fake-pair-cookie"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("response body leaked cookie fragment %q: %s", secret, raw)
			}
		}
	}
}

func TestWereadPairCloseWipesMemoryAndIsIdempotent(t *testing.T) {
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	addr := sess.Address()
	if err := sess.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	select {
	case <-sess.Done():
	default:
		t.Fatal("Done not closed after Close")
	}
	sess.mu.Lock()
	token, code, cookie := sess.token, sess.code, sess.cookie
	sess.mu.Unlock()
	if token != "" || code != "" || cookie != "" {
		t.Fatalf("secrets kept after Close: token=%d code=%d cookie=%d", len(token), len(code), len(cookie))
	}
	if sess.Status() != WereadPairClosed {
		t.Fatalf("status after Close = %q, want closed", sess.Status())
	}
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("payload/code available after Close")
	}
	if conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("listener still open after Close")
	}
}

func TestWereadPairCandidateOrderingPrefersPrivateLAN(t *testing.T) {
	got := wereadPairOrderAddresses([]wereadPairIPCandidate{
		{IP: "203.0.113.9", Private: false, Order: 0},
		{IP: "10.0.0.5", Private: true, Order: 1},
		{IP: "192.168.1.24", Private: true, Order: 2},
		{IP: "10.0.0.5", Private: true, Order: 3},
		{IP: "", Private: true, Order: 4},
	})
	want := []string{"10.0.0.5", "192.168.1.24", "203.0.113.9"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("address order = %v, want %v", got, want)
	}
	if !wereadPairSkipInterface("utun3") || !wereadPairSkipInterface("bridge0") || wereadPairSkipInterface("en0") {
		t.Fatal("virtual interface filter is wrong")
	}
}

func mustHexBytes(t *testing.T, text string) []byte {
	t.Helper()
	out, err := hex.DecodeString(text)
	if err != nil {
		t.Fatalf("bad test hex: %v", err)
	}
	return out
}

func TestWereadPairManualClaimWithoutTokenUsesECDH(t *testing.T) {
	sess, err := StartWereadPair(pairTestCookie, WereadPairOptions{
		Addresses:   []string{"127.0.0.1"},
		CloseGrace:  400 * time.Millisecond,
		DisableMDNS: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	parsed := parsePairTestPayload(t, sess.Payload())
	clientPriv, err := ecdh.X25519().NewPrivateKey(mustHexBytes(t, "77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a"))
	if err != nil {
		t.Fatal(err)
	}
	clientPub := base64.RawURLEncoding.EncodeToString(clientPriv.PublicKey().Bytes())
	post := func(id, code, pub string) (int, map[string]any, string) {
		body := fmt.Sprintf(`{"id":%q,"code":%q,"nonce":"manual","pub":%q}`, id, code, pub)
		resp, err := http.Post("http://"+parsed.addr+WereadPairClaimPath, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out, string(raw)
	}
	// Manual claims must carry an ephemeral public key; a request without one
	// is rejected before counting as a wrong attempt.
	wrong := "000000"
	if wrong == parsed.code {
		wrong = "111111"
	}
	if status, _, raw := post("", wrong, ""); status != http.StatusBadRequest {
		t.Fatalf("manual claim without pub = %d %s, want 400", status, raw)
	}
	// A wrong code with a valid public key counts against the attempt limit.
	if status, body, raw := post("", wrong, clientPub); status != http.StatusForbidden || body["attemptsLeft"] != float64(4) {
		t.Fatalf("manual wrong code = %d %s, want 403 attemptsLeft 4", status, raw)
	}
	// Manual entry with the right code and no token claims the single session.
	status, body, raw := post("", parsed.code, clientPub)
	if status != http.StatusOK || body["alg"] != WereadPairAlgorithm {
		t.Fatalf("manual claim = %d %s, want 200 AES-256-GCM", status, raw)
	}
	spub, ok := body["spub"].(string)
	if !ok || spub == "" || spub == clientPub {
		t.Fatalf("manual claim spub = %v, want fresh server public key", body["spub"])
	}
	if _, err := decodeWereadPairPublicKey(spub); err != nil {
		t.Fatalf("manual claim spub invalid: %v", err)
	}
	cookie, err := openWereadPairManualClaim(body["alg"].(string), body["salt"].(string), body["iv"].(string), body["ct"].(string), parsed.code, clientPriv, spub)
	if err != nil || cookie != pairTestCookie {
		t.Fatalf("manual claim decryption failed: err=%v", err)
	}
	// The consumed session rejects any replay with 410.
	if status, _, raw := post("", parsed.code, clientPub); status != http.StatusGone {
		t.Fatalf("manual replay = %d %s, want 410", status, raw)
	}
	pairTestWaitDone(t, sess)
}

func TestWereadPairManualVectorUsesECDHSharedSecret(t *testing.T) {
	// RFC 7748 X25519 test vector: Alice private, Bob public and their shared
	// secret. The manual key derivation mixes the code with that shared secret.
	shared := []byte{
		0x4a, 0x5d, 0x9d, 0x5b, 0xa4, 0xce, 0x2d, 0xe1, 0x72, 0x8e, 0x3b, 0xf4, 0x80, 0x35, 0x0f, 0x25,
		0xe0, 0x7e, 0x21, 0xc9, 0x47, 0xd1, 0x9e, 0x33, 0x76, 0xf0, 0x9b, 0x3c, 0x1e, 0x16, 0x17, 0x42,
	}
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	iv := []byte{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21}
	manualData := "manual-cookie=fake; demo=1"
	expectedCT := []byte{
		53, 101, 115, 141, 95, 211, 138, 38, 162, 245, 117, 156, 60, 177, 148, 113,
		69, 66, 28, 170, 209, 135, 74, 182, 81, 39, 10, 29, 132, 206, 17, 15,
		149, 250, 4, 144, 167, 110, 155, 56, 40, 79,
	}
	enc := base64.RawURLEncoding
	sharedB64 := enc.EncodeToString(shared)
	key := testHKDF([]byte(pairTestVectorCode+":"+sharedB64), salt, wereadPairHKDFInfo, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	// The deterministic vector is a fixed expected value; it fails if the
	// manual IKM derivation stops using the X25519 shared secret.
	if ct := gcm.Seal(nil, iv, []byte(manualData), nil); !bytes.Equal(ct, expectedCT) {
		t.Fatal("manual vector ciphertext changed")
	}
	alicePriv, err := ecdh.X25519().NewPrivateKey(mustHexBytes(t, "77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a"))
	if err != nil {
		t.Fatal(err)
	}
	bobPubBytes := mustHexBytes(t, "de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f")
	bobPubB64 := enc.EncodeToString(bobPubBytes)
	plain, err := openWereadPairManualClaim("AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(expectedCT), pairTestVectorCode, alicePriv, bobPubB64)
	if err != nil || plain != manualData {
		t.Fatalf("manual ECDH vector decrypt = %q err=%v", plain, err)
	}
	// Wrong server key, malformed spub, wrong code and the old code-only
	// derivation must all fail closed.
	alicePubB64 := enc.EncodeToString(alicePriv.PublicKey().Bytes())
	badCases := []struct {
		name string
		code string
		pub  string
	}{
		{"wrong server key", pairTestVectorCode, alicePubB64},
		{"bad spub", pairTestVectorCode, "AAAA"},
		{"wrong code", "839205", bobPubB64},
	}
	for _, tc := range badCases {
		if got, err := openWereadPairManualClaim("AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(expectedCT), tc.code, alicePriv, tc.pub); err == nil {
			t.Fatalf("%s decrypted to %q", tc.name, got)
		}
	}
	if got, err := OpenWereadPairClaim("AES-256-GCM", enc.EncodeToString(salt), enc.EncodeToString(iv), enc.EncodeToString(expectedCT), pairTestVectorCode, ""); err == nil {
		t.Fatalf("code-only derivation decrypted manual vector to %q", got)
	}
}

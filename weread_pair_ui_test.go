package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

const wereadPairTestCookie = "session=fake-ui-cookie; demo-vid=1001; demo-skey=demo-skey-1"

type wereadPairTestClaim struct {
	addr string
	id   string
	code string
}

func parseWereadPairTestPayload(t *testing.T, payload string) wereadPairTestClaim {
	t.Helper()
	u, err := url.Parse(payload)
	if err != nil {
		t.Fatalf("payload %q: %v", payload, err)
	}
	q := u.Query()
	return wereadPairTestClaim{addr: q.Get("addr"), id: q.Get("id"), code: q.Get("code")}
}

// setupWereadPairUI prepares a window with MDNS disabled and a controllable
// clock. The returned advance moves the injected clock forward.
func setupWereadPairUI(t *testing.T, signedIn bool) (*App, *Window, *ui.Tester, func(time.Duration)) {
	t.Helper()
	oldMDNS := wereadPairDisableMDNS
	wereadPairDisableMDNS = true
	clock := time.Unix(1700000000, 0)
	oldNow := wereadPairNow
	wereadPairNow = func() time.Time { return clock }
	t.Cleanup(func() {
		wereadPairDisableMDNS = oldMDNS
		wereadPairNow = oldNow
	})
	oldAvail := wereadWebViewAvailable
	wereadWebViewAvailable = func(*Window) bool { return false }
	t.Cleanup(func() { wereadWebViewAvailable = oldAvail })

	a, w := setupWorkspaceTestApp(t)
	if signedIn {
		if err := a.Store.SetWereadCookie(context.Background(), wereadPairTestCookie); err != nil {
			t.Fatal(err)
		}
		if err := a.ReloadWeread(); err != nil {
			t.Fatal(err)
		}
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	t.Cleanup(w.stopWereadPair)
	return a, w, tt, func(d time.Duration) { clock = clock.Add(d) }
}

func wereadPairTestPort(t *testing.T, addr string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("address %q: %v", addr, err)
	}
	return port
}

func haddrReachable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func waitListenerClosed(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !haddrReachable(addr) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("listener at %s still accepted connections", addr)
}

func claimWereadPair(t *testing.T, sess *core.WereadPairSession) *http.Response {
	t.Helper()
	parsed := parseWereadPairTestPayload(t, sess.Payload())
	body := fmt.Sprintf(`{"id":%q,"code":%q,"nonce":"ui-test"}`, parsed.id, parsed.code)
	resp, err := http.Post("http://"+parsed.addr+core.WereadPairClaimPath, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("claim post: %v", err)
	}
	return resp
}

// openWereadPairTab opens the footer's sign-in entry and switches the sheet to
// its pairing tab, the path a reader takes to hand a code to the phone.
func openWereadPairTab(t *testing.T, tt *ui.Tester, zh bool) {
	t.Helper()
	entry := "Sign in / LAN Pair"
	tab := "LAN Pair"
	if zh {
		entry = "登录 / 局域网配对"
		tab = "局域网配对"
	}
	if err := tt.Click(entry); err != nil {
		t.Fatalf("click %s: %v", entry, err)
	}
	tt.Frame()
	if err := tt.Click(tab); err != nil {
		t.Fatalf("click %s tab: %v", tab, err)
	}
	tt.Frame()
}

func TestWereadPairNavOpensSignedOutGuidanceThenWaitingPanel(t *testing.T) {
	a, w, tt, _ := setupWereadPairUI(t, false)

	openWereadPairTab(t, tt, false)
	if !w.wereadLoginOpen || w.resolvedWereadLoginTab() != wereadLoginTabPair {
		t.Fatalf("pair tab should stay open: open=%v tab=%q", w.wereadLoginOpen, w.resolvedWereadLoginTab())
	}
	for _, want := range []string{"LAN Pair", "Sign in on this Mac first", "QR sign-in"} {
		if !tt.HasText(want) {
			t.Fatalf("signed-out pair panel missing %q; texts=%v", want, tt.Texts())
		}
	}
	if w.wereadPair != nil {
		t.Fatal("signed-out Mac must not start a pairing session")
	}

	// Signing in on this Mac enables the pair tab.
	if err := a.Store.SetWereadCookie(context.Background(), wereadPairTestCookie); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.wereadPair == nil {
		t.Fatal("pairing session did not start after sign-in")
	}
	sess := w.wereadPair
	code := sess.Code()
	if len(code) != 6 {
		t.Fatalf("pairing code = %q, want 6 digits", code)
	}
	for _, want := range []string{code, sess.Address(), "TTL · ", "One-time X25519 encrypted handoff. Expires immediately on claim.", "Close"} {
		if !tt.HasText(want) {
			t.Fatalf("waiting pair panel missing %q; texts=%v", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("Pairing QR code"); !ok {
		t.Fatalf("pairing QR image is missing from the panel; texts=%v", tt.Texts())
	}
	if !strings.HasPrefix(sess.Payload(), "folio-pair://v1?addr=") || strings.Contains(sess.Payload(), "demo-skey") {
		t.Fatalf("unexpected QR payload: %q", sess.Payload())
	}
	// The advertised listener answers the LAN precheck.
	info, err := http.Get("http://" + sess.Address() + core.WereadPairInfoPath)
	if err != nil {
		t.Fatalf("info request: %v", err)
	}
	info.Body.Close()
	if info.StatusCode != http.StatusOK {
		t.Fatalf("info status = %d, want 200", info.StatusCode)
	}

	// Chinese copy follows the locale.
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"局域网配对", code, "一次性 X25519 加密配对，手机领取后立即失效。", "关闭"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese pair panel missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Regenerating closes the old listener and issues a fresh token, code and
	// address before the new one is shown.
	tt.SetLocale("en")
	tt.Frame()
	oldAddr := sess.Address()
	oldCode := sess.Code()
	oldPayload := sess.Payload()
	w.regenerateWereadPair()
	tt.Frame()
	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("regenerated session did not close")
	}
	waitListenerClosed(t, oldAddr)
	if w.wereadPair == nil || w.wereadPair == sess {
		t.Fatal("regenerate did not replace the session")
	}
	if w.wereadPair.Payload() == oldPayload || w.wereadPair.Code() == oldCode {
		t.Fatal("regenerate reused the old token or code")
	}
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("old session kept its payload or code after regenerate")
	}
	// The old port must not serve the new session: they are separate listeners.
	if want := wereadPairTestPort(t, oldAddr); want == wereadPairTestPort(t, w.wereadPair.Address()) && oldAddr == w.wereadPair.Address() {
		t.Fatal("regenerate reused the same address")
	}

	// Switching tabs closes the listener immediately.
	curAddr := w.wereadPair.Address()
	if err := tt.Click("Manual"); err != nil {
		t.Fatalf("click Manual cookie: %v", err)
	}
	tt.Frame()
	if w.wereadPair != nil {
		t.Fatalf("switching to manual tab did not stop the pairing session (tab=%q texts=%v)", w.resolvedWereadLoginTab(), tt.Texts())
	}
	waitListenerClosed(t, curAddr)
}

func TestWereadPairCloseCancelsStopsListener(t *testing.T) {
	_, w, tt, _ := setupWereadPairUI(t, true)
	openWereadPairTab(t, tt, false)
	sess := w.wereadPair
	if sess == nil {
		t.Fatal("expected a pairing session")
	}
	addr := sess.Address()
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("click Close: %v", err)
	}
	tt.Frame()
	if w.wereadLoginOpen {
		t.Fatal("cancel should close the modal")
	}
	if w.wereadPair != nil {
		t.Fatal("cancel should drop the pairing session")
	}
	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not close the session")
	}
	waitListenerClosed(t, addr)
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("cancel kept payload or code in memory")
	}
}

func TestWereadPairModalSuccessStateAndDone(t *testing.T) {
	_, w, tt, _ := setupWereadPairUI(t, true)
	openWereadPairTab(t, tt, false)
	sess := w.wereadPair
	addr := sess.Address()
	resp := claimWereadPair(t, sess)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("claim status = %d body=%s", resp.StatusCode, raw)
	}
	tt.Frame()
	for _, want := range []string{"Sent to phone", "Done"} {
		if !tt.HasText(want) {
			t.Fatalf("success state missing %q; texts=%v", want, tt.Texts())
		}
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "demo-skey") {
		t.Fatal("success UI leaked the cookie")
	}
	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("success did not close the listener")
	}
	waitListenerClosed(t, addr)
	if err := tt.Click("Done"); err != nil {
		t.Fatalf("click Done: %v", err)
	}
	tt.Frame()
	if w.wereadLoginOpen || w.wereadPair != nil {
		t.Fatalf("Done should close the modal and drop the session: open=%v pair=%v", w.wereadLoginOpen, w.wereadPair != nil)
	}

	tt.SetLocale("zh-CN")
	openWereadPairTab(t, tt, true)
	second := w.wereadPair
	if second == nil {
		t.Fatal("Chinese pair entry did not start a session")
	}
	resp = claimWereadPair(t, second)
	resp.Body.Close()
	tt.Frame()
	for _, want := range []string{"已发送到手机", "完成"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese success state missing %q; texts=%v", want, tt.Texts())
		}
	}
}

func TestWereadPairModalExpiredStateClosesAndAllowsRegenerate(t *testing.T) {
	_, w, tt, advance := setupWereadPairUI(t, true)
	openWereadPairTab(t, tt, false)
	sess := w.wereadPair
	addr := sess.Address()
	advance(121 * time.Second)
	tt.Frame()
	for _, want := range []string{"Expired", "Regenerate", "Code expired after 120s"} {
		if !tt.HasText(want) {
			t.Fatalf("expired state missing %q; texts=%v", want, tt.Texts())
		}
	}
	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("expired session did not close")
	}
	waitListenerClosed(t, addr)
	if sess.Payload() != "" || sess.Code() != "" {
		t.Fatal("expired session kept payload or code")
	}
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"已过期", "配对码已超过 120 秒有效期"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese expired state missing %q; texts=%v", want, tt.Texts())
		}
	}
	// Regenerating from the expired state starts a new valid session.
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.wereadPair == nil || w.wereadPair == sess {
		t.Fatal("regenerate from expired state did not start a fresh session")
	}
	if w.wereadPair.Remaining(wereadPairNow()) <= 0 {
		t.Fatal("regenerated session is not valid")
	}
	if !tt.HasText("一次性 X25519 加密配对，手机领取后立即失效。") {
		t.Fatalf("regenerated waiting panel missing copy; texts=%v", tt.Texts())
	}
}

func TestWereadPairStartErrorStateAndRetry(t *testing.T) {
	_, w, tt, _ := setupWereadPairUI(t, true)
	oldStart := wereadPairStart
	wereadPairStart = func(string, core.WereadPairOptions) (*core.WereadPairSession, error) {
		return nil, errors.New("cannot open a local pairing port")
	}
	t.Cleanup(func() { wereadPairStart = oldStart })

	openWereadPairTab(t, tt, false)
	for _, want := range []string{"Pairing connection failed", "cannot open a local pairing port", "Regenerate", "Cancel"} {
		if !tt.HasText(want) {
			t.Fatalf("error state missing %q; texts=%v", want, tt.Texts())
		}
	}
	if w.wereadPair != nil {
		t.Fatal("failed start must leave no session")
	}
	// Retrying after the port is available again recovers.
	wereadPairStart = oldStart
	if err := tt.Click("Regenerate"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.wereadPair == nil {
		t.Fatal("regenerate after error did not start a session")
	}
	if !tt.HasText("One-time X25519 encrypted handoff. Expires immediately on claim.") {
		t.Fatalf("recovered panel missing waiting copy; texts=%v", tt.Texts())
	}
}

func TestWereadPairLeavingWorkspaceClosesSession(t *testing.T) {
	_, w, tt, _ := setupWereadPairUI(t, true)
	openWereadPairTab(t, tt, false)
	sess := w.wereadPair
	if sess == nil {
		t.Fatal("expected session")
	}
	addr := sess.Address()
	w.selectWorkspace(WorkspaceRSS)
	select {
	case <-sess.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("leaving the WeRead workspace did not close the pairing session")
	}
	waitListenerClosed(t, addr)
	if w.wereadLoginOpen || w.wereadPair != nil {
		t.Fatalf("leaving workspace should close modal and session: open=%v pair=%v", w.wereadLoginOpen, w.wereadPair != nil)
	}
}

func saveWereadPairEvidence(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("FOLIO_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	img := tt.Image()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// TestWereadPairEvidenceShots renders the modal states into PNGs when
// FOLIO_EVIDENCE_DIR is set, for the review evidence folder. It asserts the
// key copy of each state so the captures cannot silently go stale.
func TestWereadPairEvidenceShots(t *testing.T) {
	_, w, tt, advance := setupWereadPairUI(t, false)
	openWereadPairTab(t, tt, false)
	if !tt.HasText("Sign in on this Mac first") {
		t.Fatalf("signed-out state copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-signedout-light-en.png")
	tt.SetLocale("zh-CN")
	tt.SetDark(true)
	tt.Frame()
	if !tt.HasText("请先在此 Mac 登录微信读书") {
		t.Fatalf("Chinese dark signed-out copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-signedout-dark-zh.png")

	if err := w.app.Store.SetWereadCookie(context.Background(), wereadPairTestCookie); err != nil {
		t.Fatal(err)
	}
	if err := w.app.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	tt.SetLocale("en")
	tt.SetDark(false)
	tt.Frame()
	if !tt.HasText("One-time X25519 encrypted handoff. Expires immediately on claim.") {
		t.Fatalf("waiting copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-waiting-light-en.png")
	tt.SetLocale("zh-CN")
	tt.SetDark(true)
	tt.Frame()
	saveWereadPairEvidence(t, tt, "mac-pair-waiting-dark-zh.png")
	tt.SetDark(false)

	// Expired state.
	sess := w.wereadPair
	advance(121 * time.Second)
	tt.Frame()
	if !tt.HasText("已过期") {
		t.Fatalf("expired copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-expired-light-zh.png")
	tt.SetLocale("en")
	tt.Frame()
	saveWereadPairEvidence(t, tt, "mac-pair-expired-light-en.png")

	// Success state on a fresh session.
	if err := tt.Click("Regenerate"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.wereadPair == nil || w.wereadPair == sess {
		t.Fatal("regenerate failed in evidence shot")
	}
	resp := claimWereadPair(t, w.wereadPair)
	resp.Body.Close()
	tt.Frame()
	if !tt.HasText("Sent to phone") {
		t.Fatalf("success copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-success-light-en.png")
	tt.SetLocale("zh-CN")
	tt.SetDark(true)
	tt.Frame()
	saveWereadPairEvidence(t, tt, "mac-pair-success-dark-zh.png")

	// Error state.
	oldStart := wereadPairStart
	wereadPairStart = func(string, core.WereadPairOptions) (*core.WereadPairSession, error) {
		return nil, errors.New("cannot open a local pairing port")
	}
	defer func() { wereadPairStart = oldStart }()
	tt.SetDark(false)
	tt.Frame()
	w.startWereadPairSession()
	tt.Frame()
	if !tt.HasText("配对连接失败") {
		t.Fatalf("Chinese error copy missing; texts=%v", tt.Texts())
	}
	saveWereadPairEvidence(t, tt, "mac-pair-error-light-zh.png")
}

package core

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultImageTimeout bounds one picture download: a server that accepts the
// connection and then stalls must end in the reader's failed-image placeholder
// rather than hold the frame forever.
const DefaultImageTimeout = 15 * time.Second

const avifMaxInputBytes = 20 << 20

// DefaultImageUserAgent identifies image fetches as a standard desktop browser
// so CDNs that reject Go's default user agent still serve article pictures and
// favicons.
const DefaultImageUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// imageReferers is the per-source header table a picture's host can require. A
// CDN that guards against hotlinking refuses a request that arrives without a
// Referer and serves it to one that names a site: sspai's picture CDN answers
// 403 "deny by referer access rule" to an empty Referer and 200 to any other, so
// its pictures need a reader to claim sspai's own address. A host that is
// missing from the table is sent no Referer, as before.
var imageReferers = map[string]string{
	"cdnfile.sspai.com":    "https://sspai.com/",
	"cdn.sspai.com":        "https://sspai.com/",
	"cdn-static.sspai.com": "https://sspai.com/",
	"img.lancdn.com":       "https://www.landian.news/",
	"static.lancdn.com":    "https://www.landian.news/",
	"cdn.tw93.fun":         "https://weekly.tw93.fun/",
	"cdn.fliggy.com":       "https://weekly.tw93.fun/",
	"mmbiz.qpic.cn":        "https://mp.weixin.qq.com/",
	"mmbiz.qlogo.cn":       "https://mp.weixin.qq.com/",
}

// NewImageClient is the HTTP client the app downloads pictures with: it sends
// the Referer a picture's host requires, and gives one transient failure a
// second chance. Pictures then stay in netimage's memory and on its disk, as
// their servers' caching headers say, so a second open of the same article
// shows them without asking again. timeout bounds one download, whole.
func NewImageClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultImageTimeout
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: &imageTransport{base: http.DefaultTransport},
	}
}

// imageTransport adds the Referer a picture's host requires before the request
// leaves, and asks once more after a transient failure. Everything else passes
// through untouched, so a request that already carries a Referer keeps it.
type imageTransport struct {
	base http.RoundTripper
	// rules is the table to look a host up in; nil is imageReferers, and a test
	// gives its own so it can serve pictures from its own host.
	rules map[string]string
}

func (t *imageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.send(req)
	if err == nil || !replayable(req) {
		return maybeTranscodeAVIF(req, res), err
	}
	res, err = t.send(req)
	return maybeTranscodeAVIF(req, res), err
}

// send makes one attempt: the request with its Referer rule applied, or the
// request as it stands when its host has no rule or it already names a site.
func (t *imageTransport) send(req *http.Request) (*http.Response, error) {
	next := req
	needClone := false
	referer := ""
	if req.Header.Get("Referer") == "" {
		if r := t.refererFor(req.URL); r != "" {
			referer = r
			needClone = true
		}
	}
	needUA := req.Header.Get("User-Agent") == ""
	needAccept := req.Header.Get("Accept") == ""
	if needClone || needUA || needAccept {
		next = req.Clone(req.Context())
		if referer != "" {
			next.Header.Set("Referer", referer)
		}
		if needUA {
			next.Header.Set("User-Agent", DefaultImageUserAgent)
		}
		if needAccept {
			next.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif,image/svg+xml,image/*;q=0.5")
		}
	}
	return t.base.RoundTrip(next)
}

func maybeTranscodeAVIF(req *http.Request, res *http.Response) *http.Response {
	if res == nil || res.Body == nil || res.StatusCode != http.StatusOK {
		return res
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]))
	urlPath := ""
	if req != nil && req.URL != nil {
		urlPath = strings.ToLower(req.URL.Path)
	}
	looksAVIFHeader := contentType == "image/avif" || strings.HasSuffix(urlPath, ".avif")
	if !looksAVIFHeader {
		return res
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, avifMaxInputBytes+1))
	_ = res.Body.Close()
	if err != nil {
		res.Body = io.NopCloser(bytes.NewReader(raw))
		return res
	}
	if !isAVIFBytes(raw) {
		res.Body = io.NopCloser(bytes.NewReader(raw))
		return res
	}
	if converted, ok := convertAVIFToPNG(req.Context(), raw); ok {
		res.Body = io.NopCloser(bytes.NewReader(converted))
		res.ContentLength = int64(len(converted))
		res.Header = res.Header.Clone()
		res.Header.Set("Content-Type", "image/png")
		res.Header.Set("Content-Length", strconv.Itoa(len(converted)))
		res.Header.Del("Content-Encoding")
		return res
	}
	res.Body = io.NopCloser(bytes.NewReader(raw))
	return res
}

func isAVIFBytes(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	brand := string(data[8:12])
	return brand == "avif" || brand == "avis" || brand == "mif1"
}

// refererFor returns the Referer a picture's address must claim, or "" when its
// host requires none. A rule is keyed by host alone - lowercased and without
// user info, port, path, query or fragment - so one rule covers every picture a
// source publishes, whatever address the article around it has.
func (t *imageTransport) refererFor(picture *url.URL) string {
	if picture == nil {
		return ""
	}
	rules := t.rules
	if rules == nil {
		rules = imageReferers
	}
	return rules[strings.ToLower(picture.Hostname())]
}

// replayable reports whether asking again is safe and could still help. A
// picture has no body to replay and no side effect to repeat, so a download that
// failed on the wire is worth one more request; one the caller gave up on, or
// whose deadline has already passed, is not.
func replayable(req *http.Request) bool {
	return req.Body == nil && req.GetBody == nil && req.Context().Err() == nil
}

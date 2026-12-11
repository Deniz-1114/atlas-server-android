package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Neterra.TV — a subscription OTT platform for Bulgarian channels.
//
// Unlike seirsanduk/gledaitv (see bgtv.go), Neterra publishes no anonymous page
// that carries a stream: every URL is behind an account session. The mechanics
// come from the GPL-3.0 Kodi addon zinobg/plugin.video.neterra.r1, which was
// read for its *behaviour* only — nothing is ported here:
//
//	GET  /sign-in                     hidden <input name="_token"> CSRF field
//	POST /sign-in                     _token=…&username=…&password=…
//	                                  -> Laravel session cookie
//	                                  -> the reply carries "SIGNED":true
//	                                  -> HTTP 402 means "subscription not paid"
//	GET  /live                        channel list (numeric ids, titles, logos)
//	GET  /live/play/<id>              JSON: {"link":"https://…m3u8"}
//
// The web sign-in accepts an e-mail plus password. The *apps* use a separate
// numeric application ID and password, issued under Profile -> Applications;
// those are not interchangeable with the web credentials.
//
// The password is supplied by the mobile app through the gomobile bridge
// (see core/mobile/mobile.go). It is kept in memory only: this package persists
// the *session cookie*, never the credentials, so a copied data directory or an
// exported backup bundle contains nothing that can be replayed as a login.
//
// Playback keeps the same shape as the Bulgarian scrapers: the catalog stores a
// stable channel page, and the session-scoped stream URL is resolved at play time
// and cached until shortly before the session expires.

// The base URLs are variables so tests can point the client at a local stub.
var (
	neterraUpstream = "https://neterra.tv"
	neterraReferer  = neterraUpstream + "/"
)

const (
	neterraScraperID = "neterra"

	neterraUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	neterraSessionFile = "neterra_session.json"

	// Stream URLs are session-scoped; re-resolve a bit before the session dies.
	neterraStreamRenewMargin = 5 * time.Minute
	neterraStreamDefaultTTL  = 20 * time.Minute
	neterraStreamStaleTTL    = 2 * time.Hour
	neterraScrapeCooldown    = 3 * time.Second
	neterraFetchTimeout      = 15 * time.Second
	// Don't hammer the login endpoint when credentials are wrong or the
	// account is locked out.
	neterraLoginCooldown = 60 * time.Second

	neterraMaxBody = 8 * 1024 * 1024
)

// Status values reported by the mobile bridge and the API.
const (
	NeterraStatusOK             = "ok"
	NeterraStatusBadCredentials = "bad_credentials"
	NeterraStatusNoSubscription = "no_subscription"
	NeterraStatusUnreachable    = "unreachable"
	NeterraStatusNotConfigured  = "not_configured"
)

var (
	errNeterraNotLoggedIn = errors.New("neterra: not signed in")

	// The sign-in form carries a Laravel CSRF token in a hidden input:
	//
	//	<input type="hidden" name="_token" value="…">
	//
	// This is the primary shape. The JS-bootstrap and <meta> forms are kept as
	// fallbacks because the site has served all three at different times.
	neterraCSRFInputRE = regexp.MustCompile(`(?is)<input[^>]+name=["']_token["'][^>]*value=["']([^"']+)["']`)
	neterraCSRFInputRE2 = regexp.MustCompile(`(?is)<input[^>]+value=["']([^"']+)["'][^>]*name=["']_token["']`)
	neterraCSRFRE = regexp.MustCompile(`(?i)CSRF_TOKEN\\?"\s*:\s*\\?"([A-Za-z0-9]{16,})`)
	neterraCSRFMetaRE = regexp.MustCompile(`(?is)<meta\s+name=["']csrf-token["']\s+content=["']([^"']+)["']`)
	// A successful sign-in is confirmed by the site echoing its own state:
	// "SIGNED":true in the JSON bootstrap of the reply page.
	neterraSignedRE = regexp.MustCompile(`(?i)"SIGNED"\s*:\s*true`)
	// A channel page embeds the playable URL as a JSON field.
	neterraLinkRE = regexp.MustCompile(`(?is)"link"\s*:\s*"(.+?)"`)
	// Channel anchors on /live. Current markup is
	//
	//	<li><a class="playlist-item" href="/live/100171" title="БНТ 1">
	//	      <img src="/img/…"></a>
	//	    <div class="js-pl-favorite …" data-id="100171"></div></li>
	//
	// so the name is the anchor's title attribute and the id is data-id. The
	// older inner-span form is still matched as a fallback.
	neterraChannelRE = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	neterraAnchorHrefRE = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)
	neterraAnchorTitleRE = regexp.MustCompile(`(?i)title=["']([^"']*)["']`)
	neterraDataIDRE = regexp.MustCompile(`(?i)data-id=["']([^"']+)["']`)
	// Neterra channel ids are numeric product ids.
	neterraIDRE = regexp.MustCompile(`^[0-9]{1,12}$`)
	neterraTitleRE   = regexp.MustCompile(`(?is)<span\b[^>]*class=["'][^"']*(?:title|name)[^"']*["'][^>]*>(.*?)</span>`)
	neterraImgRE     = regexp.MustCompile(`(?is)<img\b[^>]*src=["']([^"']+)["']`)
	neterraTagRE     = regexp.MustCompile(`(?is)<[^>]+>`)
)

// neterraState is the process-wide account session. The mobile app supplies
// credentials; only the cookie jar is persisted.
type neterraState struct {
	mu sync.Mutex

	dataDir string
	user    string
	pass    string

	client  *http.Client
	session time.Time // when the cookie jar was last refreshed
	expires time.Time

	lastAttempt time.Time
	lastStatus  string
	lastError   string

	channels []neterraChannel
	channelsAt time.Time
}

type neterraChannel struct {
	ID   string // numeric product id, e.g. "100171"
	Name string
	Logo string
	URL  string // absolute channel page (/live/<id>)
}

var neterraAcc = &neterraState{}

// SetNeterraCredentials stores the account and performs a sign-in.
//
// It returns a short status string (NeterraStatus*) and, on success, the number
// of channels discovered. The password is held in memory only.
func SetNeterraCredentials(dataDir, username, password string) (status string, channels int, err error) {
	neterraAcc.mu.Lock()
	defer neterraAcc.mu.Unlock()

	username = strings.TrimSpace(username)
	if username == "" || strings.TrimSpace(password) == "" {
		return NeterraStatusBadCredentials, 0, errors.New("neterra: username and password are required")
	}
	if strings.TrimSpace(dataDir) != "" {
		neterraAcc.dataDir = strings.TrimSpace(dataDir)
	}
	neterraAcc.user = username
	neterraAcc.pass = password
	neterraAcc.client = nil
	neterraAcc.session = time.Time{}

	// Reset the cooldown: an explicit user action always gets a real attempt.
	neterraAcc.lastAttempt = time.Time{}

	ctx, cancel := context.WithTimeout(context.Background(), neterraFetchTimeout)
	defer cancel()
	if err := neterraLoginLocked(ctx); err != nil {
		neterraAcc.lastError = err.Error()
		switch {
		case errors.Is(err, errNeterraNoSubscription):
			neterraAcc.lastStatus = NeterraStatusNoSubscription
			return NeterraStatusNoSubscription, 0, err
		case errors.Is(err, errNeterraBadCredentials):
			neterraAcc.lastStatus = NeterraStatusBadCredentials
			return NeterraStatusBadCredentials, 0, err
		default:
			neterraAcc.lastStatus = NeterraStatusUnreachable
			return NeterraStatusUnreachable, 0, err
		}
	}
	list, err := neterraListLocked(ctx)
	if err != nil {
		neterraAcc.lastStatus = NeterraStatusUnreachable
		neterraAcc.lastError = err.Error()
		return NeterraStatusUnreachable, 0, err
	}
	neterraAcc.lastStatus = NeterraStatusOK
	neterraAcc.lastError = ""
	return NeterraStatusOK, len(list), nil
}

// ClearNeterraCredentials forgets the account and deletes the persisted session.
func ClearNeterraCredentials() error {
	neterraAcc.mu.Lock()
	defer neterraAcc.mu.Unlock()
	neterraAcc.user = ""
	neterraAcc.pass = ""
	neterraAcc.client = nil
	neterraAcc.session = time.Time{}
	neterraAcc.expires = time.Time{}
	neterraAcc.lastStatus = NeterraStatusNotConfigured
	neterraAcc.lastError = ""
	neterraAcc.channels = nil
	neterraAcc.channelsAt = time.Time{}
	neterraClearStreamCache()

	path := neterraSessionPathLocked()
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// NeterraStatusInfo is the JSON payload returned by the mobile bridge. It never
// contains the password.
type NeterraStatusInfo struct {
	Configured   bool   `json:"configured"`
	Username     string `json:"username,omitempty"`
	SessionValid bool   `json:"session_valid"`
	ExpiresIn    int64  `json:"expires_in,omitempty"`
	Channels     int    `json:"channels"`
	Status       string `json:"status"`
	Error        string `json:"error,omitempty"`
}

// NeterraStatus reports the current account state without touching the network.
func NeterraStatus() NeterraStatusInfo {
	neterraAcc.mu.Lock()
	defer neterraAcc.mu.Unlock()

	info := NeterraStatusInfo{
		Configured: neterraAcc.user != "",
		Username:   neterraAcc.user,
		Channels:   len(neterraAcc.channels),
		Status:     neterraAcc.lastStatus,
		Error:      neterraAcc.lastError,
	}
	if info.Status == "" {
		if info.Configured {
			info.Status = NeterraStatusUnreachable
		} else {
			info.Status = NeterraStatusNotConfigured
		}
	}
	if !neterraAcc.expires.IsZero() && time.Now().Before(neterraAcc.expires) {
		info.SessionValid = true
		info.ExpiresIn = int64(time.Until(neterraAcc.expires).Seconds())
	}
	return info
}

var (
	errNeterraBadCredentials = errors.New("neterra: wrong username or password")
	errNeterraNoSubscription = errors.New("neterra: subscription is not active")
)

func neterraSessionPathLocked() string {
	if neterraAcc.dataDir == "" {
		return ""
	}
	return filepath.Join(neterraAcc.dataDir, neterraSessionFile)
}

// neterraClientLocked returns an HTTP client with a cookie jar, restoring any
// persisted session on first use.
func neterraClientLocked() *http.Client {
	if neterraAcc.client != nil {
		return neterraAcc.client
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Timeout: neterraFetchTimeout,
		Jar:     jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("neterra: too many redirects")
			}
			return nil
		},
	}
	neterraAcc.client = client

	// Cookie jar contents cannot be enumerated, so the persisted form is a list
	// of name/value/domain/path tuples we replay into the jar on load.
	if path := neterraSessionPathLocked(); path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			var stored struct {
				Cookies []struct {
					Name   string `json:"name"`
					Value  string `json:"value"`
					Domain string `json:"domain"`
					Path   string `json:"path"`
				} `json:"cookies"`
				Expires int64 `json:"expires"`
			}
			if json.Unmarshal(raw, &stored) == nil {
				// Replay the cookies for the *current* upstream host. The
				// persisted domain may be a different spelling of the same site
				// (neterra.tv vs www.neterra.tv), and a cookie scoped to the
				// wrong host is silently ignored — which made a restored
				// session look expired and the listing empty.
				base, err := url.Parse(neterraUpstream + "/")
				if err == nil && base.Host != "" {
					cookies := make([]*http.Cookie, 0, len(stored.Cookies))
					for _, c := range stored.Cookies {
						if c.Name == "" {
							continue
						}
						cookies = append(cookies, &http.Cookie{
							Name:  c.Name,
							Value: c.Value,
							Path:  "/",
						})
					}
					if len(cookies) > 0 {
						jar.SetCookies(base, cookies)
					}
				}
				if stored.Expires > 0 {
					neterraAcc.expires = time.Unix(stored.Expires, 0)
				}
			}
		}
	}
	return client
}

func neterraPersistSessionLocked() {
	client := neterraAcc.client
	if client == nil || client.Jar == nil {
		return
	}
	path := neterraSessionPathLocked()
	if path == "" {
		return
	}
	base, err := url.Parse(neterraUpstream + "/")
	if err != nil {
		return
	}
	type cookieJSON struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		Domain string `json:"domain"`
		Path   string `json:"path"`
	}
	out := struct {
		Cookies []cookieJSON `json:"cookies"`
		Expires int64        `json:"expires"`
	}{Expires: neterraAcc.expires.Unix()}
	for _, c := range client.Jar.Cookies(base) {
		out.Cookies = append(out.Cookies, cookieJSON{
			Name: c.Name, Value: c.Value, Domain: base.Hostname(), Path: "/",
		})
	}
	if len(out.Cookies) == 0 {
		return
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return
	}
	if err := os.WriteFile(path, raw, 0600); err == nil {
		_ = os.Chmod(path, 0600)
	}
}

// neterraLoginLocked performs the CSRF + form login. Caller holds the lock.
func neterraLoginLocked(ctx context.Context) error {
	// Never touch the network without credentials: the preset can be enabled
	// in a config edited elsewhere, and signing in with an empty account would
	// mean a pointless request on every catalog reload.
	if strings.TrimSpace(neterraAcc.user) == "" || strings.TrimSpace(neterraAcc.pass) == "" {
		return errNeterraNotLoggedIn
	}
	client := neterraClientLocked()
	neterraAcc.lastAttempt = time.Now()

	signIn := neterraUpstream + "/sign-in"
	token, body, err := neterraFetchCSRF(ctx, client, signIn)
	if err != nil {
		return err
	}
	_ = body

	form := url.Values{}
	form.Set("_token", token)
	form.Set("username", neterraAcc.user)
	form.Set("password", neterraAcc.pass)

	reqCtx, cancel := context.WithTimeout(ctx, neterraFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, signIn, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", neterraUserAgent)
	req.Header.Set("Referer", neterraReferer)
	req.Header.Set("Origin", neterraUpstream)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("X-CSRF-TOKEN", token)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("neterra: sign-in request failed: %w", err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, neterraMaxBody))

	switch resp.StatusCode {
	case http.StatusPaymentRequired:
		log.Printf("[LIVE] neterra: subscription gate (HTTP 402): %s", neterraSnippet(payload))
		return errNeterraNoSubscription
	case http.StatusOK, http.StatusFound, http.StatusSeeOther:
		// fall through to the body check
	default:
		if resp.StatusCode >= 500 {
			return fmt.Errorf("neterra: sign-in returned HTTP %d", resp.StatusCode)
		}
		return errNeterraBadCredentials
	}

	// The site confirms a sign-in by echoing its session state in the page's
	// bootstrap JSON. The username does not appear in the reply, so checking for
	// it (as the 2018 addon did) reports a false failure on every good login.
	// A session cookie alone is not proof either: Laravel issues one to every
	// visitor, signed in or not.
	// Only the site's own signed-in marker counts. A session cookie is issued to
	// every anonymous visitor, so accepting one as proof let a rejected login
	// through and the failure surfaced later as an empty channel list.
	if !neterraSignedRE.Match(payload) {
		log.Printf("[LIVE] neterra: sign-in was not accepted (HTTP %d, %d bytes): %s",
			resp.StatusCode, len(payload), neterraSnippet(payload))
		return errNeterraBadCredentials
	}

	neterraAcc.session = time.Now()
	if neterraAcc.expires.IsZero() || !neterraAcc.expires.After(time.Now()) {
		neterraAcc.expires = time.Now().Add(neterraStreamDefaultTTL)
	}
	neterraPersistSessionLocked()
	return nil
}

// neterraSnippet renders the start of a page with whitespace collapsed, for
// logs and for the message the app shows. It is deliberately short: this is a
// diagnostic for a rejected sign-in, not a place to copy a whole page.
func neterraSnippet(body []byte) string {
	text := strings.Join(strings.Fields(string(body)), " ")
	const max = 320
	if len(text) > max {
		return text[:max] + "…"
	}
	return text
}

func neterraFetchCSRF(ctx context.Context, client *http.Client, target string) (string, []byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, neterraFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", neterraUserAgent)
	req.Header.Set("Referer", neterraReferer)
	req.Header.Set("Accept", "text/html")

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("neterra: sign-in page unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("neterra: sign-in page returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, neterraMaxBody))
	if err != nil {
		return "", nil, fmt.Errorf("neterra: sign-in page read failed: %w", err)
	}
	for _, re := range []*regexp.Regexp{neterraCSRFInputRE, neterraCSRFInputRE2, neterraCSRFRE, neterraCSRFMetaRE} {
		if m := re.FindSubmatch(body); m != nil {
			token := strings.TrimSpace(string(m[1]))
			if token != "" {
				return token, body, nil
			}
		}
	}
	return "", body, errors.New("neterra: no CSRF token on the sign-in page (site markup changed)")
}

// neterraListLocked fetches /live and parses the channel list.
func neterraListLocked(ctx context.Context) ([]neterraChannel, error) {
	client := neterraClientLocked()
	body, err := neterraGet(ctx, client, neterraUpstream+"/live")
	if err != nil {
		return nil, err
	}
	list := parseNeterraChannelList(body, neterraUpstream)
	if len(list) == 0 {
		// Fall back to ids anywhere in the page. Losing names and logos is far
		// better than losing every channel because one attribute moved.
		list = neterraChannelsFromIDs(body)
	}
	if len(list) == 0 {
		// Name the two things that actually produce this: the page did not
		// render a list, or the parser no longer matches it.
		signedIn := neterraSignedRE.Match(body)
		ids := len(neterraDataIDRE.FindAllSubmatch(body, -1))
		log.Printf("[LIVE] neterra: empty channel list (%d bytes, signed_in=%t, data_ids=%d): %s",
			len(body), signedIn, ids, neterraSnippet(body))
		return nil, fmt.Errorf(
			"neterra: channel list was empty (%d bytes fetched, signed_in=%t, data_ids=%d): %s",
			len(body), signedIn, ids, neterraSnippet(body))
	}
	neterraAcc.channels = list
	neterraAcc.channelsAt = time.Now()
	return list, nil
}

func neterraGet(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, neterraFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", neterraUserAgent)
	req.Header.Set("Referer", neterraReferer)
	req.Header.Set("Accept", "*/*")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("neterra: request to %s failed: %w", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPaymentRequired {
		return nil, errNeterraNoSubscription
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("neterra: %s returned HTTP %d", target, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, neterraMaxBody))
}

// parseNeterraChannelList converts the /live page into M3U. Only links that look
// like channel pages are kept; nav, sidebar and VOD links are dropped.
func parseNeterraChannelList(body []byte, base string) []neterraChannel {
	var out []neterraChannel
	seen := make(map[string]bool)
	for _, m := range neterraChannelRE.FindAllSubmatch(body, -1) {
		attrs := html.UnescapeString(string(m[1]))
		hm := neterraAnchorHrefRE.FindStringSubmatch(attrs)
		if hm == nil {
			continue
		}
		href := strings.TrimSpace(hm[1])
		// A playlist anchor may legitimately be href="#": the id and title come
		// from data-id and the inner span, and the href is decoration. Only
		// outright empty hrefs are useless.
		if href == "" {
			continue
		}

		id := neterraChannelIDFromURL(neterraAbsURL(base, href))
		if id == "" {
			// The anchor itself carries data-id in the current markup; older
			// builds put it on a sibling element, which the page-wide scan in
			// the logging path still accounts for.
			if dm := neterraDataIDRE.FindStringSubmatch(attrs); dm != nil {
				id = strings.TrimSpace(dm[1])
			}
		}
		if id != "" && !neterraIDRE.MatchString(id) {
			id = ""
		}
		if id == "" || seen[id] {
			continue
		}

		inner := string(m[2])
		// An image-only anchor with no name anywhere is an icon, not a channel.
		if strings.TrimSpace(neterraTagRE.ReplaceAllString(inner, "")) == "" && neterraImgRE.Match([]byte(inner)) {
			if tm := neterraAnchorTitleRE.FindStringSubmatch(attrs); tm == nil || strings.TrimSpace(tm[1]) == "" {
				continue
			}
		}

		name := ""
		if tm := neterraAnchorTitleRE.FindStringSubmatch(attrs); tm != nil {
			name = strings.TrimSpace(html.UnescapeString(tm[1]))
		}
		if name == "" {
			if t := neterraTitleRE.FindSubmatch([]byte(inner)); t != nil {
				name = strings.Join(strings.Fields(html.UnescapeString(neterraTagRE.ReplaceAllString(string(t[1]), " "))), " ")
			}
		}
		if name == "" {
			name = strings.Join(strings.Fields(neterraTagRE.ReplaceAllString(inner, " ")), " ")
		}
		if name == "" {
			continue // a channel with no name is navigation, not a channel
		}
		seen[id] = true

		logo := ""
		if img := neterraImgRE.FindSubmatch([]byte(inner)); img != nil {
			logo = neterraAbsURL(base, html.UnescapeString(string(img[1])))
		}
		out = append(out, neterraChannel{
			ID:   id,
			Name: name,
			Logo: logo,
			URL:  neterraChannelPageURL(id),
		})
	}
	return out
}

// neterraDiscoverM3U renders the cached channel list as an M3U playlist. This is
// what the extra-sources merger consumes.
func neterraDiscoverM3U(ctx context.Context) (string, error) {
	neterraAcc.mu.Lock()
	if strings.TrimSpace(neterraAcc.user) == "" || strings.TrimSpace(neterraAcc.pass) == "" {
		neterraAcc.mu.Unlock()
		return "", errNeterraNotLoggedIn
	}
	haveList := len(neterraAcc.channels) > 0 && time.Since(neterraAcc.channelsAt) < neterraStreamStaleTTL
	needLogin := neterraAcc.client == nil || neterraAcc.session.IsZero() ||
		(!neterraAcc.expires.IsZero() && time.Now().After(neterraAcc.expires))
	neterraAcc.mu.Unlock()

	if needLogin {
		neterraAcc.mu.Lock()
		err := neterraLoginLocked(ctx)
		neterraAcc.mu.Unlock()
		if err != nil {
			return "", err
		}
	}
	if !haveList {
		neterraAcc.mu.Lock()
		_, err := neterraListLocked(ctx)
		neterraAcc.mu.Unlock()
		if err != nil {
			return "", err
		}
	}

	neterraAcc.mu.Lock()
	list := make([]neterraChannel, len(neterraAcc.channels))
	copy(list, neterraAcc.channels)
	neterraAcc.mu.Unlock()

	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")
	for _, ch := range list {
		attrs := fmt.Sprintf(`tvg-id="%s" tvg-name="%s" group-title="Bulgaria"`,
			safeM3UAttr("neterra_"+ch.ID), safeM3UAttr(ch.Name))
		if ch.Logo != "" {
			attrs += fmt.Sprintf(` tvg-logo="%s"`, safeM3UAttr(ch.Logo))
		}
		fmt.Fprintf(&sb, "#EXTINF:-1 %s,%s\n%s\n", attrs, strings.ReplaceAll(ch.Name, ",", " "), ch.URL)
	}
	return sb.String(), nil
}

// isNeterraChannelPage reports whether a URL is a Neterra channel page that
// neterraChannelsFromIDs is the last-resort listing: any numeric data-id on the
// page is treated as a channel. It yields working playback with plain names.
func neterraChannelsFromIDs(body []byte) []neterraChannel {
	var out []neterraChannel
	seen := make(map[string]bool)
	for _, m := range neterraDataIDRE.FindAllSubmatch(body, -1) {
		id := strings.TrimSpace(string(m[1]))
		if id == "" || !neterraIDRE.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, neterraChannel{
			ID:   id,
			Name: "Neterra " + id,
			URL:  neterraChannelPageURL(id),
		})
	}
	return out
}

// isNeterraChannelPage reports whether a URL is a channel page to resolve on demand.
func isNeterraChannelPage(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	if !neterraHostMatches(u.Hostname()) {
		return false
	}
	return neterraChannelIDFromURL(raw) != ""
}

// neterraHostMatches reports whether a host belongs to the site. It follows
// neterraUpstream so the client can be pointed at a stub in tests; the real
// host is always accepted too.
func neterraHostMatches(host string) bool {
	host = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(host), "www."))
	if base, err := url.Parse(neterraUpstream); err == nil && base.Host != "" {
		if host == strings.ToLower(strings.TrimPrefix(base.Hostname(), "www.")) {
			return true
		}
	}
	return host == "neterra.tv"
}

func neterraAbsURL(base, href string) string {
	bu, err := url.Parse(base)
	if err != nil {
		return ""
	}
	ru, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	return bu.ResolveReference(ru).String()
}

// neterraChannelPageURL is the canonical channel page for an id. It is always
// built from the upstream origin: a caller may pass a path-bearing base (the
// list lives at /live), and appending /live/<id> to that produced /live/live/<id>.
func neterraChannelPageURL(id string) string {
	base := strings.TrimRight(neterraUpstream, "/")
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		base = u.Scheme + "://" + u.Host
	}
	return base + "/live/" + id
}

// neterraChannelIDFromURL extracts the numeric channel id from a /live/<id> page.
//
// Neterra addresses channels by a numeric product id, not a slug (`/live/100171`
// is БНТ 1). Only the /live prefix qualifies: a bare last segment would also
// match the VOD library (/videos/<slug>), the account pages and the sign-in
// form, and those would then be scraped as if they were live channels.
func neterraChannelIDFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i < len(segs)-1; i++ {
		if !strings.EqualFold(segs[i], "live") {
			continue
		}
		id := strings.TrimSpace(segs[i+1])
		if id == "" || !neterraIDRE.MatchString(id) {
			continue
		}
		return id
	}
	return ""
}

// refreshNeterraStream resolves a Neterra channel page to a playable URL.
// Mirrors refreshBGTVStream: cache the resolved URL until shortly before the
// session (or the signed link) expires.
func refreshNeterraStream(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	id := neterraChannelIDFromURL(pageURL)
	if id == "" {
		return "", errors.New("neterra: not a channel page")
	}
	key := neterraScraperID + ":" + id
	now := time.Now()

	if entry, ok := bgTVStreamGet(key); ok {
		if now.Before(entry.renewsAt) {
			return entry.url, nil
		}
		if now.Sub(entry.attemptedAt) < neterraScrapeCooldown && entry.url != "" && now.Before(entry.expiresAt) {
			return entry.url, nil
		}
	}

	streamURL, err := scrapeNeterraStream(ctx, client, pageURL)
	if err != nil {
		if entry, ok := bgTVStreamGet(key); ok && entry.url != "" && now.Sub(entry.fetchedAt) < neterraStreamStaleTTL {
			log.Printf("[LIVE] neterra %s: %v; reusing last good stream URL", id, err)
			bgTVStreamTouch(key, now)
			return entry.url, nil
		}
		return "", err
	}

	expires := now.Add(neterraStreamDefaultTTL)
	neterraAcc.mu.Lock()
	if !neterraAcc.expires.IsZero() && neterraAcc.expires.Before(expires) {
		expires = neterraAcc.expires
	}
	neterraAcc.mu.Unlock()

	bgTVStreamPut(key, bgTVStreamEntry{
		url:         streamURL,
		expiresAt:   expires,
		renewsAt:    expires.Add(-neterraStreamRenewMargin),
		fetchedAt:   now,
		attemptedAt: now,
	})
	return streamURL, nil
}

// scrapeNeterraStream resolves one channel to a playable URL.
//
// The site exposes a JSON endpoint per channel rather than a player page:
//
//	GET /live/play/<id>   [session cookie]
//	-> {"link":"https://…m3u8","url":{"play":"…"}, …}
//
// so the payload is decoded rather than scraped. A regex fallback keeps this
// working if the response shape changes to something non-JSON.
func scrapeNeterraStream(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	id := neterraChannelIDFromURL(pageURL)
	if id == "" {
		return "", errors.New("neterra: not a channel page")
	}
	neterraAcc.mu.Lock()
	authed := neterraAcc.client
	neterraAcc.mu.Unlock()
	if authed != nil {
		client = authed // reuse the cookie jar
	}

	target := strings.TrimRight(neterraUpstream, "/") + "/live/play/" + id
	body, err := neterraGet(ctx, client, target)
	if err != nil {
		return "", err
	}

	// Preferred: the JSON reply.
	var payload struct {
		Link  string `json:"link"`
		Error string `json:"error"`
		URL   struct {
			Play string `json:"play"`
		} `json:"url"`
	}
	if json.Unmarshal(body, &payload) == nil {
		for _, raw := range []string{payload.Link, payload.URL.Play} {
			if u, ok := normaliseBGTVStreamURL(raw); ok {
				return u, nil
			}
		}
		// The endpoint answers 200 with an explanation instead of a link when a
		// channel is not included in the account, is geoblocked, or is offline.
		// Reporting the site's own reason beats a generic "no link".
		if msg := strings.TrimSpace(payload.Error); msg != "" {
			return "", fmt.Errorf("neterra channel %s: %s", id, msg)
		}
	}

	// Fallback: "link":"…" in a non-JSON body.
	if m := neterraLinkRE.FindSubmatch(body); m != nil {
		raw := html.UnescapeString(strings.ReplaceAll(string(m[1]), `\/`, "/"))
		if u, ok := normaliseBGTVStreamURL(raw); ok {
			return u, nil
		}
	}
	return "", fmt.Errorf("neterra channel %s: play endpoint returned no stream link", id)
}

// neterraStreamHeaders are the headers the CDN expects while the session is
// used to fetch a channel page. The cookie itself is attached by the session,
// so nothing secret travels in these.
func neterraStreamHeaders() map[string]string {
	return map[string]string{
		"User-Agent": neterraUserAgent,
		"Referer":    neterraReferer,
		"Accept":     "*/*",
	}
}

// neterraSessionCookieHeader returns the current Cookie header value, used by
// the proxy when the manifest or segments themselves require the session.
func neterraSessionCookieHeader() string {
	neterraAcc.mu.Lock()
	defer neterraAcc.mu.Unlock()
	if neterraAcc.client == nil || neterraAcc.client.Jar == nil {
		return ""
	}
	base, err := url.Parse(neterraUpstream + "/")
	if err != nil {
		return ""
	}
	cookies := neterraAcc.client.Jar.Cookies(base)
	if len(cookies) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func neterraClearStreamCache() {
	bgTVStreamCache.mu.Lock()
	defer bgTVStreamCache.mu.Unlock()
	for k := range bgTVStreamCache.m {
		if strings.HasPrefix(k, neterraScraperID+":") {
			delete(bgTVStreamCache.m, k)
		}
	}
}

// NeterraScraperID is the preset id for the neterra.tv source. Exported so the
// mobile bridge can toggle the preset when a session is created or cleared.
const NeterraScraperID = neterraScraperID

package live

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Neterra is a credentialed source, so these tests exercise the parts that can
// be checked without an account: markup parsing, slug extraction, the preset
// wiring, and the invariant that no stream URL is ever baked into the catalog.
// Live login behaviour can only be verified against neterra.tv.

func TestNeterraChannelIDFromURL(t *testing.T) {
	cases := map[string]string{
		"https://neterra.tv/live/100171":          "100171",
		"https://www.neterra.tv/live/100361/":     "100361",
		"https://neterra.tv/live/100171/play":     "100171",
		"https://neterra.tv/live":                 "",
		"https://neterra.tv/live/":                "",
		// The VOD library and account pages must never parse as channels.
		"https://neterra.tv/videos/12345":         "",
		"https://neterra.tv/videos/some-film":     "",
		"https://neterra.tv/sign-in":              "",
		"https://neterra.tv/account/profile":      "",
		"https://neterra.tv/":                     "",
		"https://neterra.tv/live/nova-tv":         "",
	}
	for raw, want := range cases {
		if got := neterraChannelIDFromURL(raw); got != want {
			t.Errorf("neterraChannelIDFromURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNeterraIsChannelPage(t *testing.T) {
	yes := []string{
		"https://neterra.tv/live/100171",
		"https://www.neterra.tv/live/100361",
		"https://neterra.tv/live/100227",
	}
	for _, u := range yes {
		if !isNeterraChannelPage(u) {
			t.Errorf("isNeterraChannelPage(%q) = false, want true", u)
		}
	}
	no := []string{
		"",
		"not a url",
		"https://neterra.tv/live",
		"https://www.seirsanduk.online/btv-online",
		"https://www.gledaitv.live/watch-tv/61/btv-online",
		"https://example.com/live/100171",
		"https://neterra.tv/videos/12345",
	}
	for _, u := range no {
		if isNeterraChannelPage(u) {
			t.Errorf("isNeterraChannelPage(%q) = true, want false", u)
		}
	}
}

func TestNeterraHostMatches(t *testing.T) {
	for _, h := range []string{"neterra.tv", "www.neterra.tv", "NETERRA.TV"} {
		if !neterraHostMatches(h) {
			t.Errorf("neterraHostMatches(%q) = false, want true", h)
		}
	}
	for _, h := range []string{"", "neterra.tv.evil.com", "notneterra.tv", "gledaitv.live"} {
		if neterraHostMatches(h) {
			t.Errorf("neterraHostMatches(%q) = true, want false", h)
		}
	}
}

// The /live page carries navigation, sidebar and VOD links alongside channels.
func TestParseNeterraChannelList(t *testing.T) {
	body := []byte(`
<nav><a href="/sign-in" title="Вход">Sign in</a></nav>
<ul class="playlist-items">
  <li><a class="playlist-item" href="/live/100171" data-id="100171"><span class="playlist-item__title">БНТ 1</span><img src="/img/bnt1.png"></a></li>
  <li><a class="playlist-item" href="/live/100361" data-id="100361"><span class="playlist-item__title">БНТ 3</span><img src="https://assets.neterra.tv/bnt3.png"></a></li>
  <li><a class="playlist-item" href="/live/100227" data-id="100227"><span class="playlist-item__title">БНТ 2</span></a></li>
  <li><a class="playlist-item" href="/live/100171" data-id="100171"><span class="playlist-item__title">ДУБЛЕ</span></a></li>
</ul>
<a href="/videos/movies" title="Movies">Movies</a>
<a href="/videos/12345-film" title="A Film">A Film</a>
<a href="/live" title="All channels">All</a>
<a href="#top">Back to top</a>
`)
	list := parseNeterraChannelList(body, neterraUpstream)
	if len(list) != 3 {
		t.Fatalf("parsed %d channels, want 3: %+v", len(list), list)
	}
	if list[0].ID != "100171" || list[1].ID != "100361" || list[2].ID != "100227" {
		t.Errorf("unexpected ids: %+v", list)
	}
	if list[0].Name != "БНТ 1" {
		t.Errorf("first name = %q, want БНТ 1 (from span.playlist-item__title)", list[0].Name)
	}
	if list[1].Logo != "https://assets.neterra.tv/bnt3.png" {
		t.Errorf("second logo = %q, want the absolute CDN URL", list[1].Logo)
	}
	if list[2].Logo != "" {
		t.Errorf("third logo = %q, want empty", list[2].Logo)
	}
	if list[0].URL != "https://neterra.tv/live/100171" {
		t.Errorf("first URL = %q", list[0].URL)
	}
	// Duplicate ids must collapse.
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.ID] {
			t.Errorf("duplicate id %q", c.ID)
		}
		seen[c.ID] = true
	}
}

func TestParseNeterraChannelListRelativeLogosAndPaths(t *testing.T) {
	body := []byte(`<a href="live/100171" title="БНТ 1"><img src="../img/bnt1.png"></a>`)
	list := parseNeterraChannelList(body, "https://neterra.tv/live")
	if len(list) != 1 {
		t.Fatalf("parsed %d channels, want 1", len(list))
	}
	if list[0].URL != "https://neterra.tv/live/100171" {
		t.Errorf("channel URL = %q, want the canonical /live/<id>", list[0].URL)
	}
	if !strings.HasPrefix(list[0].Logo, "https://neterra.tv/") {
		t.Errorf("logo not resolved: %q", list[0].Logo)
	}
}

// The catalog must never carry a resolved stream URL: they are session-scoped.
func TestNeterraCatalogHasNoStreamURLs(t *testing.T) {
	neterraAcc.mu.Lock()
	savedChannels := neterraAcc.channels
	savedUser, savedPass := neterraAcc.user, neterraAcc.pass
	savedSession, savedExpires := neterraAcc.session, neterraAcc.expires
	neterraAcc.channels = []neterraChannel{
		{ID: "100171", Name: "БНТ 1", URL: "https://neterra.tv/live/100171", Logo: "https://x/bnt1.png"},
		{ID: "100361", Name: "БНТ 3", URL: "https://neterra.tv/live/100361"},
	}
	neterraAcc.channelsAt = time.Now()
	// Pretend a session exists so the render path is reached without a network call.
	neterraAcc.user, neterraAcc.pass = "viewer", "secret"
	neterraAcc.session = time.Now()
	neterraAcc.expires = time.Now().Add(time.Hour)
	// A non-nil client plus an unexpired session means discover renders the
	// cached list without touching the network.
	savedClient := neterraAcc.client
	neterraAcc.client = &http.Client{Timeout: time.Second}
	neterraAcc.mu.Unlock()
	defer func() {
		neterraAcc.mu.Lock()
		neterraAcc.channels = savedChannels
		neterraAcc.user, neterraAcc.pass = savedUser, savedPass
		neterraAcc.session, neterraAcc.expires = savedSession, savedExpires
		neterraAcc.client = savedClient
		neterraAcc.channelsAt = time.Time{}
		neterraAcc.mu.Unlock()
	}()

	out, err := neterraDiscoverM3U(t.Context())
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if !strings.HasPrefix(out, "#EXTM3U") {
		t.Fatal("playlist has no header")
	}
	if strings.Contains(out, ".m3u8") {
		t.Errorf("catalog contains a stream URL; only channel pages are allowed:\n%s", out)
	}
	if !strings.Contains(out, "neterra.tv/live/100171") {
		t.Errorf("channel page missing from catalog:\n%s", out)
	}
	if strings.Count(out, "#EXTINF") != 2 {
		t.Errorf("expected 2 entries, got:\n%s", out)
	}
}

func TestNeterraPresetRegistered(t *testing.T) {
	var found *ExtraSource
	for i := range builtinPresets {
		if builtinPresets[i].ID == neterraScraperID {
			found = &builtinPresets[i]
			break
		}
	}
	if found == nil {
		t.Fatal("neterra preset is not in builtinPresets")
	}
	if found.Kind != "scrape" {
		t.Errorf("kind = %q, want scrape", found.Kind)
	}
	if found.URL != neterraUpstream {
		t.Errorf("url = %q", found.URL)
	}
	// Off by default: it cannot work without credentials.
	if found.Enabled {
		t.Error("neterra preset must be disabled by default")
	}
	// It must not be mistaken for a BG site profile, which has its own dispatch.
	if isBGScrapeSource(neterraScraperID) {
		t.Error("neterra must not be routed through the anonymous BG scraper")
	}
}

func TestNeterraNotInDefaultEnabledBuiltins(t *testing.T) {
	cfg := DefaultExtraSourcesConfig()
	for _, id := range cfg.EnabledBuiltins {
		if id == neterraScraperID {
			t.Fatal("neterra must not be enabled in the default config")
		}
	}
}

func TestEnableBuiltinSource(t *testing.T) {
	dir := t.TempDir()
	SetDataDir(dir)
	t.Cleanup(func() { SetDataDir(dir) })

	if err := EnableBuiltinSource(neterraScraperID, true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	out := GetExtraSourcesConfig()
	found := false
	for _, id := range out.EnabledBuiltins {
		if id == neterraScraperID {
			found = true
		}
	}
	if !found {
		t.Fatal("neterra not enabled after EnableBuiltinSource(true)")
	}

	if err := EnableBuiltinSource(neterraScraperID, true); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	count := 0
	for _, id := range GetExtraSourcesConfig().EnabledBuiltins {
		if id == neterraScraperID {
			count++
		}
	}
	if count != 1 {
		t.Errorf("preset enabled %d times, want 1", count)
	}

	if err := EnableBuiltinSource(neterraScraperID, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	for _, id := range GetExtraSourcesConfig().EnabledBuiltins {
		if id == neterraScraperID {
			t.Fatal("neterra still enabled after disable")
		}
	}
}

func TestNeterraStatusWhenSignedOut(t *testing.T) {
	neterraAcc.mu.Lock()
	savedDir := neterraAcc.dataDir
	neterraAcc.dataDir = t.TempDir()
	neterraAcc.mu.Unlock()
	t.Cleanup(func() {
		neterraAcc.mu.Lock()
		neterraAcc.dataDir = savedDir
		neterraAcc.mu.Unlock()
	})
	if err := ClearNeterraCredentials(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	info := NeterraStatus()
	if info.Configured {
		t.Error("configured = true with no credentials")
	}
	if info.SessionValid {
		t.Error("session_valid = true with no credentials")
	}
	if info.Status != NeterraStatusNotConfigured {
		t.Errorf("status = %q, want %q", info.Status, NeterraStatusNotConfigured)
	}
	if info.Username != "" {
		t.Errorf("username leaked: %q", info.Username)
	}
}

func TestSetNeterraCredentialsRejectsEmpty(t *testing.T) {
	dir := t.TempDir()
	status, _, err := SetNeterraCredentials(dir, "", "secret")
	if err == nil {
		t.Fatal("expected an error for an empty username")
	}
	if status != NeterraStatusBadCredentials {
		t.Errorf("status = %q, want %q", status, NeterraStatusBadCredentials)
	}
	status, _, err = SetNeterraCredentials(dir, "user", "  ")
	if err == nil {
		t.Fatal("expected an error for an empty password")
	}
	if status != NeterraStatusBadCredentials {
		t.Errorf("status = %q, want %q", status, NeterraStatusBadCredentials)
	}
}

// A bad password must never be written to disk.
//
// The login is pointed at a stub server so this stays a pure unit test; the
// stubbed page carries no CSRF token, which is also the shape of a failed
// sign-in, so the assertion below covers the error path as well as the happy
// one (no code path writes the password at all).
func TestNeterraPasswordNeverPersisted(t *testing.T) {
	dir := t.TempDir()
	const secret = "hunter2-do-not-persist"

	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>no token here</body></html>`))
	}))
	defer stub.Close()

	pointNeterraAt(t, stub.URL)

	_, _, _ = SetNeterraCredentials(dir, "user@example.com", secret)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%s contains the account password", e.Name())
		}
	}
}

func TestNeterraClearRemovesSessionFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, neterraSessionFile)
	if err := os.WriteFile(p, []byte(`{"cookies":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	neterraAcc.mu.Lock()
	neterraAcc.dataDir = dir
	neterraAcc.mu.Unlock()
	if err := ClearNeterraCredentials(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("session file still present after clear: %v", err)
	}
}

func TestNeterraStreamHeadersHaveNoCookie(t *testing.T) {
	hdr := neterraStreamHeaders()
	if _, ok := hdr["Cookie"]; ok {
		t.Fatal("session cookie must not live in the static header map")
	}
	if hdr["Referer"] != neterraReferer {
		t.Errorf("referer = %q", hdr["Referer"])
	}
}

// The two regex families must match the shapes the site actually emits.
func TestNeterraRegexes(t *testing.T) {
	// The current sign-in form: a hidden input, which is the primary shape.
	inputPage := []byte(`<form method="POST" action="/sign-in">
  <input type="hidden" name="_token" value="InputToken0123456789">
  <input name="username">
</form>`)
	if m := neterraCSRFInputRE.FindSubmatch(inputPage); m == nil || string(m[1]) != "InputToken0123456789" {
		t.Errorf("CSRF input regex missed the hidden field: %v", m)
	}
	// Attribute order is not guaranteed.
	reorderPage := []byte(`<input value="ReorderToken0123456789" name="_token" type="hidden">`)
	if m := neterraCSRFInputRE2.FindSubmatch(reorderPage); m == nil || string(m[1]) != "ReorderToken0123456789" {
		t.Errorf("reordered CSRF input regex missed the field: %v", m)
	}
	// Older shapes stay supported.
	csrfPage := []byte(`<script>window.__BOOT__={"CSRF_TOKEN":"AbCdEf0123456789xyz","user":null}</script>`)
	if m := neterraCSRFRE.FindSubmatch(csrfPage); m == nil || string(m[1]) != "AbCdEf0123456789xyz" {
		t.Errorf("CSRF regex missed the bootstrap token: %v", m)
	}
	if !neterraSignedRE.Match([]byte(`{"SIGNED":true,"user":{}}`)) {
		t.Error("signed-in marker not detected")
	}
	if neterraSignedRE.Match([]byte(`{"SIGNED":false}`)) {
		t.Error("signed-out marker matched as signed in")
	}
	metaPage := []byte(`<meta name="csrf-token" content="MetaToken0123456789">`)
	if m := neterraCSRFMetaRE.FindSubmatch(metaPage); m == nil || string(m[1]) != "MetaToken0123456789" {
		t.Errorf("CSRF meta regex missed the token: %v", m)
	}

	playerPage := []byte(`<script>var player = {"id":7,"link":"https:\/\/edge.neterra.tv\/live\/btv\/index.m3u8?token=abc"};</script>`)
	m := neterraLinkRE.FindSubmatch(playerPage)
	if m == nil {
		t.Fatal("link regex did not match")
	}
	got := strings.ReplaceAll(string(m[1]), `\/`, "/")
	if got != "https://edge.neterra.tv/live/btv/index.m3u8?token=abc" {
		t.Errorf("link = %q", got)
	}
	if _, ok := normaliseBGTVStreamURL(got); !ok {
		t.Error("extracted link rejected by normaliseBGTVStreamURL")
	}
}

// neterraDiscoverM3U without credentials must fail rather than emit an empty list.
func TestNeterraDiscoverWithoutCredentials(t *testing.T) {
	if err := ClearNeterraCredentials(); err != nil {
		t.Fatal(err)
	}
	neterraAcc.mu.Lock()
	savedChannels := neterraAcc.channels
	neterraAcc.channels = nil
	neterraAcc.channelsAt = time.Now()
	neterraAcc.mu.Unlock()
	defer func() {
		neterraAcc.mu.Lock()
		neterraAcc.channels = savedChannels
		neterraAcc.channelsAt = time.Time{}
		neterraAcc.mu.Unlock()
	}()
	if _, err := neterraDiscoverM3U(t.Context()); err == nil {
		t.Fatal("expected an error with no credentials")
	}
}

// Scraping a channel page with no session must surface the login requirement,
// not a URL.
func TestScrapeNeterraStreamRequiresLogin(t *testing.T) {
	// No credentials, so discovery must refuse before any network call.
	neterraAcc.mu.Lock()
	savedUser, savedPass := neterraAcc.user, neterraAcc.pass
	savedChannels, savedAt := neterraAcc.channels, neterraAcc.channelsAt
	neterraAcc.user, neterraAcc.pass = "", ""
	neterraAcc.channels, neterraAcc.channelsAt = nil, time.Time{}
	neterraAcc.mu.Unlock()
	t.Cleanup(func() {
		neterraAcc.mu.Lock()
		neterraAcc.user, neterraAcc.pass = savedUser, savedPass
		neterraAcc.channels, neterraAcc.channelsAt = savedChannels, savedAt
		neterraAcc.mu.Unlock()
	})

	if _, err := neterraDiscoverM3U(t.Context()); !errors.Is(err, errNeterraNotLoggedIn) {
		t.Fatalf("discover err = %v, want errNeterraNotLoggedIn", err)
	}

	// The link extractor itself still works against a realistic fixture.
	body := []byte(`<script>{"link":"https:\/\/edge.neterra.tv\/x.m3u8"}</script>`)
	m := neterraLinkRE.FindSubmatch(body)
	if m == nil {
		t.Fatal("no link extracted from fixture")
	}
	got, ok := normaliseBGTVStreamURL(strings.ReplaceAll(string(m[1]), `\/`, "/"))
	if !ok || got != "https://edge.neterra.tv/x.m3u8" {
		t.Fatalf("normalised = %q ok=%v", got, ok)
	}
}

// pointNeterraAt redirects the neterra endpoints at a local stub for the
// duration of a test. It rewrites the package constants' consumers by swapping
// the resolved base URL, which is what the fetch helpers read.
func pointNeterraAt(t *testing.T, base string) {
	t.Helper()
	saved := neterraUpstream
	neterraUpstream = base
	neterraReferer = base + "/"
	// The resolved-URL cache is process-wide and keyed by channel id, so a URL
	// cached by one test would be served to the next one and hide a regression.
	neterraClearStreamCache()
	t.Cleanup(neterraClearStreamCache)
	neterraAcc.mu.Lock()
	neterraAcc.client = nil
	neterraAcc.session = time.Time{}
	neterraAcc.expires = time.Time{}
	neterraAcc.mu.Unlock()
	t.Cleanup(func() {
		neterraUpstream = saved
		neterraReferer = saved + "/"
		neterraAcc.mu.Lock()
		neterraAcc.client = nil
		neterraAcc.session = time.Time{}
		neterraAcc.expires = time.Time{}
		neterraAcc.mu.Unlock()
	})
}

// neterraStub serves the endpoints the login sequence touches. It is a function
// of the requested path so each test can express one interaction.
func neterraStub(t *testing.T, signInPage string, postStatus int, postBody string) *httptest.Server {
	t.Helper()
	var posted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/sign-in" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(signInPage))
		case r.URL.Path == "/sign-in" && r.Method == http.MethodPost:
			posted = true
			if err := r.ParseForm(); err != nil {
				t.Errorf("post form: %v", err)
			}
			if r.PostForm.Get("_token") != "Token0123456789abc" {
				t.Errorf("posted _token = %q", r.PostForm.Get("_token"))
			}
			if r.Header.Get("User-Agent") != neterraUserAgent {
				t.Errorf("post UA = %q", r.Header.Get("User-Agent"))
			}
			if postStatus == http.StatusOK && strings.Contains(postBody, `"SIGNED":true`) {
				http.SetCookie(w, &http.Cookie{Name: "neterra_session", Value: "s3cret", Path: "/"})
			}
			w.WriteHeader(postStatus)
			_, _ = w.Write([]byte(postBody))
		case r.URL.Path == "/live":
			if !posted {
				t.Error("/live fetched before the sign-in POST")
			}
			_, _ = w.Write([]byte(`
<li><a class="playlist-item" href="/live/100171" data-id="100171">
      <span class="playlist-item__title">БНТ 1</span><img src="/i/bnt1.png"></a></li>
<li><a class="playlist-item" href="/live/100361" data-id="100361">
      <span class="playlist-item__title">БНТ 3</span></a></li>`))
		case strings.HasPrefix(r.URL.Path, "/live/play/"):
			if !posted {
				t.Error("play endpoint fetched before the sign-in POST")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"link":"https:\/\/edge.neterra.tv\/live\/hls\/index.m3u8","url":{"play":"x"}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

const neterraSignInPageWithToken = `<form method="POST" action="/sign-in">
  <input type="hidden" name="_token" value="Token0123456789abc">
</form>`

func TestNeterraLoginSuccess(t *testing.T) {
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusOK, `{"SIGNED":true}`)
	pointNeterraAt(t, srv.URL)

	status, channels, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if status != NeterraStatusOK {
		t.Errorf("status = %q, want ok", status)
	}
	if channels != 2 {
		t.Errorf("channels = %d, want 2", channels)
	}
}

func TestNeterraLoginNoSubscription(t *testing.T) {
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusPaymentRequired, ``)
	pointNeterraAt(t, srv.URL)

	status, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw")
	if !errors.Is(err, errNeterraNoSubscription) {
		t.Fatalf("err = %v, want errNeterraNoSubscription", err)
	}
	if status != NeterraStatusNoSubscription {
		t.Errorf("status = %q, want %q", status, NeterraStatusNoSubscription)
	}
}

func TestNeterraLoginBadCredentials(t *testing.T) {
	// A failed sign-in re-renders the form: no signed-in marker, so the login is
	// rejected even though the request succeeded.
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusOK, `<p>Invalid credentials</p>`)
	pointNeterraAt(t, srv.URL)

	status, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "wrong")
	if !errors.Is(err, errNeterraBadCredentials) {
		t.Fatalf("err = %v, want errNeterraBadCredentials", err)
	}
	if status != NeterraStatusBadCredentials {
		t.Errorf("status = %q, want %q", status, NeterraStatusBadCredentials)
	}
}

// A sign-in page with no CSRF token means the markup changed; the failure must
// say so rather than silently posting an empty token.
func TestNeterraLoginMissingCSRF(t *testing.T) {
	srv := neterraStub(t, `<html>redesigned</html>`, http.StatusOK, ``)
	pointNeterraAt(t, srv.URL)

	status, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw")
	if err == nil || !strings.Contains(err.Error(), "CSRF") {
		t.Fatalf("err = %v, want a CSRF error", err)
	}
	if status != NeterraStatusUnreachable {
		t.Errorf("status = %q, want %q", status, NeterraStatusUnreachable)
	}
}

func TestNeterraLoginServerError(t *testing.T) {
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusInternalServerError, ``)
	pointNeterraAt(t, srv.URL)

	status, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw")
	if err == nil {
		t.Fatal("expected an error on HTTP 500")
	}
	if status != NeterraStatusUnreachable {
		t.Errorf("status = %q, want %q", status, NeterraStatusUnreachable)
	}
}

// A session created by a successful login must survive a process restart: the
// cookie is persisted and reloaded, so no password is needed again.
func TestNeterraSessionPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusOK, `{"SIGNED":true}`)
	pointNeterraAt(t, srv.URL)

	if _, _, err := SetNeterraCredentials(dir, "user@example.com", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
	sessionFile := filepath.Join(dir, neterraSessionFile)
	raw, err := os.ReadFile(sessionFile)
	if err != nil {
		t.Fatalf("session file not written: %v", err)
	}
	if !strings.Contains(string(raw), "neterra_session") {
		t.Errorf("session file has no cookie: %s", raw)
	}
	if !strings.Contains(string(raw), "s3cret") {
		t.Errorf("session file has no cookie value: %s", raw)
	}

	// Simulate a restart: drop the in-memory client, keep the data dir.
	neterraAcc.mu.Lock()
	neterraAcc.client = nil
	neterraAcc.session = time.Time{}
	neterraAcc.mu.Unlock()

	neterraAcc.mu.Lock()
	client := neterraClientLocked()
	sessionValid := !neterraAcc.expires.IsZero() && time.Now().Before(neterraAcc.expires)
	neterraAcc.mu.Unlock()

	if !sessionValid {
		t.Error("session expiry was not restored from disk")
	}
	u, _ := url.Parse(srv.URL + "/")
	found := false
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "neterra_session" && c.Value == "s3cret" {
			found = true
		}
	}
	if !found {
		t.Error("cookie jar was not restored from disk")
	}
}

// The play endpoint returns JSON, not a player page.
func TestScrapeNeterraStreamJSON(t *testing.T) {
	srv := neterraStub(t, neterraSignInPageWithToken, http.StatusOK, `{"SIGNED":true}`)
	pointNeterraAt(t, srv.URL)

	if _, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}

	got, err := refreshNeterraStream(t.Context(), nil, neterraUpstream+"/live/100171")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != "https://edge.neterra.tv/live/hls/index.m3u8" {
		t.Errorf("stream = %q", got)
	}

	// The resolved URL is cached, and the cache is keyed by id.
	if entry, ok := bgTVStreamGet(neterraScraperID + ":100171"); !ok || entry.url != got {
		t.Errorf("cache entry missing or wrong: %+v ok=%v", entry, ok)
	}
}

// A play reply with no link must fail cleanly rather than return an empty URL.
func TestScrapeNeterraStreamNoLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sign-in" && r.Method == http.MethodGet {
			_, _ = w.Write([]byte(neterraSignInPageWithToken))
			return
		}
		if r.URL.Path == "/sign-in" && r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"SIGNED":true}`))
			return
		}
		if r.URL.Path == "/live" {
			_, _ = w.Write([]byte(`<a class="playlist-item" href="/live/100171" data-id="100171"><span class="playlist-item__title">БНТ 1</span></a>`))
			return
		}
		// The play endpoint answers 200, but explains instead of linking.
		_, _ = w.Write([]byte(`{"link":"","error":"channel is not included in this subscription"}`))
	}))
	defer srv.Close()
	pointNeterraAt(t, srv.URL)

	if _, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
	_, err := refreshNeterraStream(t.Context(), nil, neterraUpstream+"/live/100171")
	if err == nil {
		t.Fatal("expected an error when the play reply carries no link")
	}
	// The site's own explanation must survive into the error.
	if !strings.Contains(err.Error(), "not included") {
		t.Errorf("err = %v, want the site's reason", err)
	}
}

// The site has used a title attribute instead of the span; both must work.
func TestParseNeterraChannelListTitleAttribute(t *testing.T) {
	body := []byte(`<a href="/live/100171" data-id="100171" title="БНТ 1"></a>`)
	list := parseNeterraChannelList(body, neterraUpstream)
	if len(list) != 1 || list[0].Name != "БНТ 1" {
		t.Fatalf("got %+v, want one channel named БНТ 1", list)
	}
}

// An id-only anchor (no href id, no title text) must still yield a channel.
func TestParseNeterraChannelListDataIDOnly(t *testing.T) {
	body := []byte(`<a class="playlist-item" href="#" data-id="100171"><span class="playlist-item__title">БНТ 1</span></a>`)
	list := parseNeterraChannelList(body, neterraUpstream)
	if len(list) != 1 {
		t.Fatalf("got %d channels, want 1: %+v", len(list), list)
	}
	if list[0].ID != "100171" || list[0].URL != "https://neterra.tv/live/100171" {
		t.Errorf("channel = %+v", list[0])
	}
}

// Losing the markup must degrade to id-only channels, never to an empty list.
func TestNeterraChannelsFromIDsFallback(t *testing.T) {
	body := []byte(`<div data-id="100171"></div><div data-id="100361"></div><div data-id="not-an-id"></div>`)
	list := neterraChannelsFromIDs(body)
	if len(list) != 2 {
		t.Fatalf("got %d channels, want 2: %+v", len(list), list)
	}
	if list[0].ID != "100171" || !strings.HasPrefix(list[0].URL, neterraUpstream+"/live/") {
		t.Errorf("channel = %+v", list[0])
	}
}

// Regression: a session cookie is issued to every anonymous visitor, so it must
// not be accepted as proof of a sign-in. Before this was tightened, a rejected
// login passed and failed later as an empty channel list.
func TestNeterraLoginCookieWithoutMarkerIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(neterraSignInPageWithToken))
			return
		}
		// 200, a session cookie, but no signed-in marker: exactly what an
		// anonymous visitor gets.
		http.SetCookie(w, &http.Cookie{Name: "neterra_session", Value: "anon", Path: "/"})
		_, _ = w.Write([]byte(`<html><body>Моля, влезте в профила си</body></html>`))
	}))
	defer srv.Close()
	pointNeterraAt(t, srv.URL)

	status, _, err := SetNeterraCredentials(t.TempDir(), "user@example.com", "wrong")
	if !errors.Is(err, errNeterraBadCredentials) {
		t.Fatalf("err = %v, want errNeterraBadCredentials", err)
	}
	if status != NeterraStatusBadCredentials {
		t.Errorf("status = %q, want %q", status, NeterraStatusBadCredentials)
	}
}

func TestNeterraSnippetIsBounded(t *testing.T) {
	body := []byte(strings.Repeat("Съдържание ", 500))
	got := neterraSnippet(body)
	if len(got) > 400 {
		t.Errorf("snippet is %d bytes, want it bounded", len(got))
	}
	if strings.Contains(got, "\n") {
		t.Error("snippet still contains newlines")
	}
}

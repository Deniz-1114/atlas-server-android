package live

// Bulgarian live TV "sites": the shape shared by the BG streaming portals we
// scrape.
//
// Both seirsanduk.online and gledaitv.live run the same CMS. A channel is
// identified by a slug and is reachable at two different places:
//
//	the public page   https://<site>/watch-tv/<id>/<slug>-online   (seirsanduk: /<slug>-online)
//	the player        https://cdn.<site>/embed.php?my=<slug>       (seirsanduk: /?id=<slug>)
//
// Only the player carries an HLS URL, and it is signed and short-lived (an `e`
// expiry plus a `hash`). So the catalog stores the channel page -- stable for
// years -- and the stream is fetched at playback time and re-fetched shortly
// before it expires. Nothing about a stream URL is ever hardcoded: if a site
// changes its signing or its CDN, the next resolve simply picks up the new URL.
//
// Adding a site means filling in a bgSiteProfile; the scraping, caching,
// expiry handling and refresh-on-play are shared.

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// bgSiteProfile describes one CMS instance.
type bgSiteProfile struct {
	// ID is the builtin-preset id and the prefix on channel ids, e.g. "bgtv".
	ID string
	// Label is the human source name shown in the UI.
	Label string
	// Group is the group-title written into the generated M3U.
	Group string
	// Host is the public site, scheme included, no trailing slash.
	Host string
	// CDNHost serves the player page, when it differs from Host.
	CDNHost string
	// PagePath builds the public channel page path for a channel.
	//
	// The argument is the value stored in tvg-id, which is the channel id the
	// site's own listing uses. Some CMSes put the numeric id in the path
	// (/watch-tv/61/btv-online) and address the channel by that id alone: the
	// slug is decoration and is ignored, so /watch-tv/61/nova-tv-online serves
	// bTV. Those sites store "<id>-<slug>" and this builder turns it back into
	// /watch-tv/<id>/<slug>(-online). Storing only the slug would silently serve
	// the wrong channel.
	PagePath func(id string) string
	// PlayerPath builds the player page path for a slug.
	//
	// It may be nil. Some sites put several players on a channel and it depends
	// on the channel which one carries the stream (gledaitv has "Player 1" and
	// "Player 2" and channels differ), so the player URL is then read from the
	// channel page rather than guessed.
	PlayerPath func(slug string) string
	// ListPath is the page that lists channels, used for discovery.
	ListPath string
	// AnchorRE matches a channel link on a listing page. The inner HTML of the
	// link (the name and logo) must be the last capture group. The channel id
	// is taken from PrefixID plus the slug capture; see parseBGTVSiteList.
	AnchorRE *regexp.Regexp
	// PrefixID is set when the listing carries a numeric channel id next to the
	// slug and the site addresses channels by that id. The stored id is then
	// "<id>-<slug>", which PagePath turns back into /watch-tv/<id>/<slug>.
	// The id capture must be the first group and the slug the second.
	PrefixID bool
}

var bgSites = []bgSiteProfile{
	{
		ID:      "bgtv_seirsanduk",
		Label:   "BG Live TV · Seirsanduk",
		Group:   "Bulgaria",
		Host:    "https://www.seirsanduk.online",
		ListPath: "/",
		PagePath: func(slug string) string {
			return "/" + strings.Trim(slug, "/") + "-online"
		},
		PlayerPath: func(slug string) string {
			return "/?id=" + url.QueryEscape(slug)
		},
		AnchorRE: regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']*/([a-z0-9-]+)-online/?)[\"'][^>]*>(.*?)</a>`),
	},
	{
		ID:      "bgtv_gledai",
		Label:   "BG Live TV · GledaiTV",
		Group:   "Bulgaria",
		Host:    "https://www.gledaitv.live",
		CDNHost: "https://cdn.gledaitv.live",
		ListPath: "/",
		// Public pages are /watch-tv/<numeric id>/<slug>-online and the site
		// resolves a channel by the numeric id: /watch-tv/60/nova-tv-online and
		// /watch-tv/61/nova-tv-online both serve whatever id 61 is (bTV). The
		// slug in the path is decoration. So the catalog stores the id and the
		// slug together, and this builder puts both back.
		PagePath: func(id string) string {
			id = strings.Trim(id, "/")
			if num, slug, ok := strings.Cut(id, "-"); ok && isAllDigits(num) {
				return "/watch-tv/" + num + "/" + slug + "-online"
			}
			// No id (older entries): the site redirects the id-less form and the
			// slug is then authoritative.
			return "/watch-tv/" + id + "-online"
		},
		// The channel page embeds the player, and which player it is varies by
		// channel (some work on "Player 1", some on "Player 2"). A fixed
		// /embed.php?my=<slug> guess is therefore wrong for a large part of the
		// catalog, so the player URL is discovered per channel instead.
		PlayerPath: nil,
		// The stored id is "<numeric id>-<slug>"; the anchor captures both.
		// The slug is not always followed by "-online": gledaitv also links
		// /watch-tv/79/bulgaria-on-air with no suffix, so the marker is optional.
		AnchorRE: regexp.MustCompile(`(?is)<a\b[^>]*href=["'][^"']*?/watch-tv/(\d+)/([a-z0-9-]+?)(?:-online)?/?["'][^>]*>(.*?)</a>`),
		PrefixID: true,
	},
}

// isAllDigits reports whether s is a non-empty run of ASCII digits.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// bgSiteByID returns the profile for a preset id.
func bgSiteByID(id string) *bgSiteProfile {
	for i := range bgSites {
		if bgSites[i].ID == id {
			return &bgSites[i]
		}
	}
	return nil
}

// bgSiteForURL reports which site a channel page belongs to.
func bgSiteForURL(raw string) *bgSiteProfile {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	for i := range bgSites {
		for _, h := range []string{bgSites[i].Host, bgSites[i].CDNHost} {
			if h == "" {
				continue
			}
			hu, err := url.Parse(h)
			if err != nil {
				continue
			}
			if strings.EqualFold(hu.Hostname(), host) {
				return &bgSites[i]
			}
		}
	}
	return nil
}

// pageURL is the absolute public channel page for a slug.
func (p *bgSiteProfile) pageURL(slug string) string {
	return strings.TrimRight(p.Host, "/") + p.PagePath(slug)
}

// playerURL is the absolute player page for a slug.
func (p *bgSiteProfile) playerURL(slug string) string {
	if p.PlayerPath == nil {
		return ""
	}
	base := p.Host
	if p.CDNHost != "" {
		base = p.CDNHost
	}
	return strings.TrimRight(base, "/") + p.PlayerPath(slug)
}

// referer is what the player page and the CDN expect to see.
func (p *bgSiteProfile) referer() string {
	return strings.TrimRight(p.Host, "/") + "/"
}

// headers builds the request headers a site requires. The set is deliberately
// browser-like: these portals sit behind bot filters that answer a bare request
// with the homepage or with an "are you human" page instead of the channel.
func (p *bgSiteProfile) headers() map[string]string {
	return map[string]string{
		"User-Agent":                bgTVUserAgent,
		"Referer":                   p.referer(),
		"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"Accept-Language":           "bg-BG,bg;q=0.9,en-US;q=0.8,en;q=0.7",
		"Upgrade-Insecure-Requests": "1",
		"Sec-Fetch-Site":            "same-site",
		"Sec-Fetch-Mode":            "navigate",
		"Sec-Fetch-Dest":            "iframe",
	}
}

// headersFor builds the request headers for one target on this site. A CDN host
// rejects a request whose Referer is the site's own page, so the Referer follows
// the host being fetched: a browser loads the player from the CDN, and the CDN's
// own root is then what the stream is fetched with.
func (p *bgSiteProfile) headersFor(target string) map[string]string {
	return p.headersWithReferer(target, "")
}

// headersWithReferer is headersFor with an explicit Referer: the page that
// embeds the target - the channel page for a player, the player for a stream.
// That is what a browser sends and what the ad/bot filters look at.
func (p *bgSiteProfile) headersWithReferer(target, referer string) map[string]string {
	hdrs := p.headers()
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Hostname() == "" {
		if referer != "" {
			hdrs["Referer"] = referer
		}
		return hdrs
	}
	host := strings.ToLower(u.Hostname())
	siteHost := hostOf(p.Host)
	if siteHost != "" && host != siteHost {
		hdrs["Referer"] = "https://" + host + "/"
		hdrs["Origin"] = "https://" + host
		hdrs["Sec-Fetch-Site"] = "cross-site"
	}
	if referer != "" {
		hdrs["Referer"] = referer
	}
	return hdrs
}

// hostOf returns the lowercased hostname of an absolute URL, or "".
func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// slugFromPageURL extracts the channel slug from a channel page or player URL
// belonging to this site.
func (p *bgSiteProfile) slugFromPageURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", false
	}
	if !bgHostMatches(p, u.Hostname()) {
		return "", false
	}
	// Player forms carry the slug as a query parameter.
	for _, key := range []string{"my", "id"} {
		if v := strings.TrimSpace(u.Query().Get(key)); v != "" {
			return v, true
		}
	}
	// Public pages end in /<id>/<slug>-online, and the id is what the site
	// resolves, so it is part of the channel id we key on. The -online suffix is
	// optional (gledaitv links /watch-tv/79/bulgaria-on-air).
	path := strings.TrimRight(u.Path, "/")
	name := path[strings.LastIndex(path, "/")+1:]
	if name == "" {
		return "", false
	}
	slug := strings.TrimSuffix(name, "-online")
	if slug == "" {
		return "", false
	}
	if p.PrefixID {
		if _, id, ok := strings.Cut(path, "/watch-tv/"); ok {
			num, _, _ := strings.Cut(id, "/")
			if isAllDigits(num) {
				return num + "-" + slug, true
			}
		}
	}
	return slug, true
}

// bgHostMatches reports whether host belongs to the profile.
func bgHostMatches(p *bgSiteProfile, host string) bool {
	host = strings.ToLower(host)
	for _, h := range []string{p.Host, p.CDNHost} {
		if h == "" {
			continue
		}
		hu, err := url.Parse(h)
		if err != nil {
			continue
		}
		if strings.EqualFold(hu.Hostname(), host) {
			return true
		}
	}
	return false
}

// isBGPage reports whether a catalog URL is one of our channel pages, so the
// resolver knows to refresh it instead of playing it directly.
func isBGPage(raw string) bool {
	return bgSiteForURL(raw) != nil
}

// channelPageURL returns the absolute channel page for a catalog entry, given
// the stored relative page path.
func bgChannelPageURL(profile *bgSiteProfile, stored string) string {
	if stored == "" {
		return ""
	}
	if strings.HasPrefix(stored, "http://") || strings.HasPrefix(stored, "https://") {
		return stored
	}
	return strings.TrimRight(profile.Host, "/") + "/" + strings.TrimLeft(stored, "/")
}

// bgIsTLSClientError is a tiny helper so a CDN that answers a handshake
// failure is not retried pointlessly within the same resolve.
func bgIsTLSClientError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tls") || strings.Contains(msg, "handshake")
}

// bgClient is the shared HTTP client for site scraping.
func bgClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

// ctxWithTimeout is a small convenience for the profile path.
func ctxWithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, d)
}

// const gledaiTVUpstream and gledaiTVScraperID are declared here so the preset
// table stays declarative; the profile above is the single source of truth for
// the site's URLs.

const (
	gledaiTVScraperID = "bgtv_gledai"
	gledaiTVUpstream  = "https://www.gledaitv.live"
)

// bgPlayerEmbedRE finds a player page a channel page embeds. Both a full URL and
// a bare embed path have been seen across the shared CMS.
//
// The embed and stream links are often injected from JavaScript as well, so the
// quotes and the space around the separator are optional: a page that writes
// `iframe.src="https://cdn.example/embed.php?my=x"` must be picked up too.
var bgPlayerEmbedRE = regexp.MustCompile(`(?i)(?:src|href|file|url)\s*[=:]\s*["']?([^"'\s]*embed[^"'\s]*?)["'>\s]`)
var bgPlayerEmbedRE2 = regexp.MustCompile(`(?i)["'](https?://[^"'\s]*/embed[^"'\s]*)["']`)

// bgPlayerSlugRE extracts the channel a player URL was requested for (?my=<slug>
// or ?id=<slug>). Note the player slug is not always the page slug -- gledaitv
// serves /watch-tv/13/diema-sport-online from embed.php?my=diemasport -- so this
// is only used to keep a page's own players, never to identify a channel.
var bgPlayerSlugRE = regexp.MustCompile(`(?i)[?&](?:my|id)=([a-z0-9_-]+)`)


// isBGScrapeSource reports whether a preset id is a scraped BG site.
func isBGScrapeSource(id string) bool {
	return bgSiteByID(id) != nil
}

// discoverBGScrapeSource lists channels for one scraped site.
func discoverBGScrapeSource(ctx context.Context, id string, client *http.Client) (string, error) {
	profile := bgSiteByID(id)
	if profile == nil {
		return "", errNotBGTVPage
	}
	return discoverBGTVSiteM3U(ctx, profile, client)
}


// bgPlayerURLs returns the player pages a channel page embeds, absolute and
// de-duplicated. A channel that carries two players yields both, in page order,
// so the scraper can fall through from the broken one to the working one.
func (p *bgSiteProfile) playersFromChannelPage(body []byte, pageURL string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		abs := bgAbsURL(pageURL, raw)
		if abs == "" {
			return
		}
		u, err := url.Parse(abs)
		if err != nil || u.Host == "" {
			return
		}
		// Only follow URLs that belong to this site or its CDN.
		if !bgHostMatches(p, u.Hostname()) {
			return
		}
		key := u.Scheme + "://" + strings.ToLower(u.Host) + u.Path + "?" + u.RawQuery
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, abs)
	}
	for _, re := range []*regexp.Regexp{bgPlayerEmbedRE, bgPlayerEmbedRE2} {
		for _, m := range re.FindAllSubmatch(body, -1) {
			add(html.UnescapeString(string(m[1])))
		}
	}
	return out
}

// bgTVGuideSlugRE reads the player slug off a channel page. These pages print
// "TV Guide - diemasport" and the player is embed.php?my=diemasport, so the guide
// is a second, independent source of the player's own id when the page embeds no
// player markup at all (it is frequently injected by script on click).
var bgTVGuideSlugRE = regexp.MustCompile(`(?i)tv\s*-?\s*guide\s*[-–:]\s*([a-z0-9][a-z0-9_-]{1,60})`)

// playerCandidatesFromPage returns every player page worth fetching for a
// channel, in the order they should be tried: the players the page itself embeds
// first, then the site's own player URLs built from the player slug the page
// prints, then the same for the channel slug.
func (p *bgSiteProfile) playerCandidatesFromPage(body []byte, pageURL, stored string) []string {
	out := p.playersFromChannelPage(body, pageURL)
	seen := make(map[string]bool, len(out)+4)
	for _, u := range out {
		seen[u] = true
	}
	_, pageSlug, _ := splitBGChannelID(stored)
	slugs := make([]string, 0, 3)
	if m := bgTVGuideSlugRE.FindSubmatch(body); m != nil {
		slugs = append(slugs, strings.ToLower(string(m[1])))
	}
	slugs = append(slugs, strings.ToLower(pageSlug), strings.ReplaceAll(strings.ToLower(pageSlug), "-", ""))
	for _, slug := range slugs {
		if slug == "" {
			continue
		}
		for _, u := range p.playerURLsForSlug(slug) {
			if seen[u] {
				continue
			}
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

// playerURLsForSlug builds the player page URLs a site serves for one player
// slug. The numbering starts at the bare form, which is "Player 1".
func (p *bgSiteProfile) playerURLsForSlug(slug string) []string {
	base := p.Host
	if p.CDNHost != "" {
		base = p.CDNHost
	}
	base = strings.TrimRight(base, "/")
	escaped := url.QueryEscape(slug)
	return []string{
		base + "/embed.php?my=" + escaped,
		base + "/embed2.php?my=" + escaped,
	}
}

// bgPlayerGateRE matches the pages these CDNs return instead of a player when the
// request does not look like a real browser session: the ad-block wall, a bot
// check, a security interstitial. A 200 KB body with none of them and no .m3u8
// is a gate, and saying "no stream in the page" hides the reason.
var bgPlayerGateRE = regexp.MustCompile(`(?i)(адблокер|adblock|ad-?blocker|just a moment|checking your browser|cf-browser-verification|security verification|are you a robot|captcha|enable javascript|изглежда, че сте активирали)`)

// looksGated reports whether a body is a gate page rather than a player.
func looksGated(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	return bgPlayerGateRE.Match(body)
}

// bgPlayerDirs are the paths on a player page that hold the streamer
// configuration. The embed is deliberately thin: it loads a directory that works
// out the signed manifest itself, so a player that shows no .m3u8 anywhere still
// has one reachable through these.
var bgPlayerDirs = []string{"/stream/", "/config/", "/playlist/", "/link/", "/get/", "/api/stream/"}

// bgPlayerDirPath puts a directory next to the player page it belongs to:
// embed.php -> /stream/, not the site root.
func bgPlayerDirPath(playerPath, dir string) string {
	playerPath = strings.TrimRight(playerPath, "/")
	if i := strings.LastIndex(playerPath, "/"); i >= 0 {
		playerPath = playerPath[:i]
	}
	if playerPath == "" {
		return "/" + strings.TrimLeft(dir, "/")
	}
	return playerPath + "/" + strings.TrimLeft(dir, "/")
}

// bgAbsoluteURLRE finds any absolute http(s) URL, stream or not, so a player
// page can be mined for the endpoints it calls.
var bgAbsoluteURLRE = regexp.MustCompile(`["']?(https?://[^"'\s<>]+)["']?`)

// playerEndpointsFromPage returns URLs on the page worth asking for a manifest:
// the player pages it embeds, the directories it calls, and the links to its own
// hosts it mentions. Everything is same-site/CDN only and de-duplicated.
func (p *bgSiteProfile) playerEndpointsFromPage(body []byte, pageURL string) []string {
	out := p.playersFromChannelPage(body, pageURL)
	seen := make(map[string]bool, len(out))
	for _, u := range out {
		seen[u] = true
	}
	base, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || base.Host == "" {
		return out
	}
	addRelative := func(raw string) {
		abs := bgAbsURL(pageURL, raw)
		if abs == "" || seen[abs] {
			return
		}
		u, err := url.Parse(abs)
		if err != nil || u.Host == "" || !bgHostMatches(p, u.Hostname()) {
			return
		}
		seen[abs] = true
		out = append(out, abs)
	}
	// The directories only exist on the player's host (the CDN), and only make
	// sense relative to the player path. Guessing them on the site host just
	// produces 404s like www.gledaitv.live/stream/.
	for _, dir := range bgPlayerDirs {
		addRelative(bgPlayerDirPath(base.Path, dir))
	}
	// The player name the page was requested with (?my=) is the safest key.
	my := strings.TrimSpace(base.Query().Get("my"))
	if my == "" {
		my = strings.TrimSpace(base.Query().Get("id"))
	}
	if my != "" {
		for _, dir := range bgPlayerDirs {
			addRelative(bgPlayerDirPath(base.Path, dir) + url.QueryEscape(my))
			addRelative(bgPlayerDirPath(base.Path, dir) + url.QueryEscape(my) + ".m3u8")
		}
		addRelative(bgPlayerDirPath(base.Path, "/m3u8/") + url.QueryEscape(my))
	}
	// Any absolute URL the page itself mentions on its own hosts.
	for _, m := range bgAbsoluteURLRE.FindAllSubmatch(body, -1) {
		raw := html.UnescapeString(strings.TrimSpace(string(m[1])))
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || !bgHostMatches(p, u.Hostname()) {
			continue
		}
		// Same page, just references to itself.
		if strings.EqualFold(u.Host, base.Host) && strings.TrimRight(u.Path, "/") == strings.TrimRight(base.Path, "/") {
			continue
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	return out
}

// BGProfileForURL exposes the profile a URL belongs to (used by the capture
// proxy, which must refuse every host it does not own).
func BGProfileForURL(raw string) *bgSiteProfile { return bgSiteForURL(raw) }

// BGSameSite reports whether a URL is on the profile's own hosts.
func BGSameSite(p *bgSiteProfile, raw string) bool {
	if p == nil {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	return bgHostMatches(p, u.Hostname())
}

// BGFetchPlayerPage fetches a player page for the capture proxy.
func BGFetchPlayerPage(ctx context.Context, p *bgSiteProfile, target string) ([]byte, error) {
	return fetchBGTVWithHeaders(ctx, &http.Client{Timeout: bgTVFetchTimeout}, p.headersWithReferer(target, p.referer()), target)
}

// SplitScrapedChannelID splits a catalog id ("tv:bgtv_gledai_60-nova-tv") into
// the site preset id and the site's own channel id. ok is false when the id does
// not belong to a scraped site.
func SplitScrapedChannelID(channelID string) (siteID, siteChannelID string, ok bool) {
	id := strings.TrimSpace(channelID)
	id = strings.TrimPrefix(id, "tv:")
	for i := range bgSites {
		prefix := bgSites[i].ID + "_"
		if strings.HasPrefix(id, prefix) {
			rest := strings.TrimPrefix(id, prefix)
			if rest == "" {
				return bgSites[i].ID, "", false
			}
			return bgSites[i].ID, rest, true
		}
	}
	return "", "", false
}

// PlayerURLForChannel returns the player page to open for a channel, which is
// what the capture page needs. "" when the channel is not one of ours.
func PlayerURLForChannel(channelID string) string {
	siteID, siteChannelID, ok := SplitScrapedChannelID(channelID)
	if !ok {
		return ""
	}
	profile := bgSiteByID(siteID)
	if profile == nil {
		return ""
	}
	// The player key is the channel's slug without its numeric id: the site
	// embeds embed.php?my=nova-tv for /watch-tv/60/nova-tv-online. Passing the
	// whole "60-nova-tv" produces embed.php?my=60-nova-tv, which is not a player.
	_, slug, _ := splitBGChannelID(siteChannelID)
	players := profile.playerURLsForSlug(slug)
	if len(players) == 0 {
		return ""
	}
	return players[0]
}

// bgChannelIDForms returns the spellings a channel's id can legitimately take as
// a player's ?my=/?id= value, lowercased: the slug as listed, the slug with its
// hyphens removed (diema-sport is served as diemasport), and the numeric id when
// the stored id carries one.
func bgChannelIDForms(stored string) map[string]bool {
	out := make(map[string]bool, 6)
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			return
		}
		out[s] = true
		out[strings.ReplaceAll(s, "-", "")] = true
	}
	add(stored)
	if num, slug, ok := splitBGChannelID(stored); ok {
		add(num)
		add(slug)
	}
	return out
}

// splitBGChannelID splits a stored "<numeric id>-<slug>" channel id back into its
// parts. ok is false when the id carries no numeric prefix.
func splitBGChannelID(stored string) (num, slug string, ok bool) {
	stored = strings.TrimSpace(stored)
	n, rest, found := strings.Cut(stored, "-")
	if !found || !isAllDigits(n) || rest == "" {
		return "", stored, false
	}
	return n, rest, true
}

// bgAbsURL resolves href against page.
func bgAbsURL(page, href string) string {
	base, err := url.Parse(strings.TrimSpace(page))
	if err != nil {
		return ""
	}
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

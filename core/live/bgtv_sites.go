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
	// PagePath builds the public channel page path for a slug.
	PagePath func(slug string) string
	// PlayerPath builds the player page path for a slug.
	PlayerPath func(slug string) string
	// ListPath is the page that lists channels, used for discovery.
	ListPath string
	// AnchorRE matches a channel link on a listing page. Group 2 must be the
	// slug, group 3 the inner HTML of the link (used for the name and logo).
	AnchorRE *regexp.Regexp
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
		// Public pages are /watch-tv/<numeric id>/<slug>-online. The id is not
		// needed to resolve a stream, so the catalog stores the slug and the
		// page is built with a path-only form that the site redirects to.
		// The site links are /watch-tv/<id>/<slug>-online, and some are
		// /watch-tv/<id>/<slug> with no suffix (/watch-tv/79/bulgaria-on-air).
		// Both are stored as plain paths; see playerURL, which needs the idless
		// form for the player.
		PagePath: func(slug string) string {
			return "/watch-tv/" + strings.Trim(slug, "/") + "-online"
		},
		PlayerPath: func(slug string) string {
			return "/embed.php?my=" + url.QueryEscape(slug)
		},
		// The slug is not always followed by "-online": gledaitv also links
		// /watch-tv/79/bulgaria-on-air with no suffix, so the marker is optional.
		// The page builder appends "-online" itself, which that URL shape accepts.
		AnchorRE: regexp.MustCompile(`(?is)<a\b[^>]*href=["'][^"']*?/watch-tv/\d+/([a-z0-9-]+?)(?:-online)?/?["'][^>]*>(.*?)</a>`),
	},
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

// headers builds the request headers a site requires.
func (p *bgSiteProfile) headers() map[string]string {
	return map[string]string{
		"User-Agent": bgTVUserAgent,
		"Referer":    p.referer(),
		"Accept":     "*/*",
	}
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
	// Public pages end in /<slug>-online.
	path := strings.TrimRight(u.Path, "/")
	name := path[strings.LastIndex(path, "/")+1:]
	if strings.HasSuffix(name, "-online") {
		slug := strings.TrimSuffix(name, "-online")
		if slug != "" {
			return slug, true
		}
	}
	return "", false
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

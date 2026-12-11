package live

import (
	"testing"
)

func TestBGAnchorGroupArity(t *testing.T) {
	// parseBGTVSiteList reads the slug from group 2 when there are 4+ capture
	// groups, else group 1. Verify each profile actually matches its own
	// listing markup with the arity we assumed.
	samples := map[string]string{
		bgTVScraperID: `<a href="https://www.seirsanduk.online/btv-online">x</a>`,
		gledaiTVScraperID: `<a href="https://www.gledaitv.live/watch-tv/61/btv-online">x</a>`,
	}
	for id, s := range samples {
		p := bgSiteByID(id)
		m := p.AnchorRE.FindAllStringSubmatch(s, -1)
		if len(m) != 1 {
			t.Fatalf("%s: pattern did not match its own sample", id)
		}
		// Each profile captures (first, slug, inner): parseBGTVSiteList reads the
		// slug from group 2 and the link HTML from group 3 when there are 4
		// groups. A profile that keeps the site's numeric channel id uses group
		// 1 for it.
		if got := len(m[0]) - 1; got != 3 {
			t.Fatalf("%s: %d capture groups, want 3", id, got)
		}
		if p.PrefixID && !isAllDigits(m[0][1]) {
			t.Fatalf("%s: first group should be the numeric channel id, got %q", id, m[0][1])
		}
		t.Logf("%s: %d groups: %v", id, len(m[0])-1, m[0][1:])
	}
}

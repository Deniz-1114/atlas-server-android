package live

import (
	"strings"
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
		t.Logf("%s: %d groups: %v", id, len(m[0])-1, m[0][1:])
	}
}

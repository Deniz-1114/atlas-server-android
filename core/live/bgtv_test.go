package live

import (
	"strings"
	"testing"
)

func TestParseBGTVChannelList(t *testing.T) {
	html := []byte(`<html><a href="/bnt-1-hd-online"><img src="logo.png">BNT 1 HD</a><a href="/bnt-1-hd-online">duplicate</a><a href="/nova-hd-online">Nova &amp; News</a></html>`)
	got := parseBGTVChannelList(html, bgTVUpstream)
	if strings.Count(got, "#EXTINF") != 2 {
		t.Fatalf("expected duplicate channel slugs to be removed; got:\n%s", got)
	}
	for _, want := range []string{"tvg-id=\"bgtv_bnt-1-hd\"", "BNT 1 HD", "Nova & News", "https://www.seirsanduk.online/bnt-1-hd-online"} {
		if !strings.Contains(got, want) {
			t.Errorf("playlist missing %q:\n%s", want, got)
		}
	}
}

func TestIsBGTVPageRestrictsHostAndPath(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://www.seirsanduk.online/bnt-online", true},
		{"https://seirsanduk.online/nova-hd-online", true},
		{"http://seirsanduk.online/bnt-online", false},
		{"https://example.com/bnt-online", false},
		{"https://seirsanduk.online/", false},
	} {
		if got := isBGTVPage(tc.url); got != tc.want {
			t.Errorf("isBGTVPage(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

package live

import "errors"

// The former "BG Live TV · Seirsanduk" source scraped https://www.seirsanduk.online
// for Bulgarian channels. It is retired because the source cannot provide a
// playable stream:
//
//   - The site has moved behind its paid service (iptvbulgaria.net). Every
//     channel page carries a login badge, and the embedded player fails to load
//     for anonymous requests, so no HLS URL is ever present in the HTML for the
//     old file/source/.m3u8 extractors to find.
//   - Its channel pages also link unrelated third-party embeds that are
//     attributed to Bulgarian channels, i.e. the crawler could surface the
//     wrong stream entirely.
//
// Previously the preset produced channel entries whose "stream URL" was the
// channel page itself, so playback always failed at resolver time.
//
// Bulgarian live TV is still fully supported through the free, open,
// machine-readable playlists that need no login:
//
//	iptv_org_bg (recommended) — https://raw.githubusercontent.com/iptv-org/iptv/master/streams/bg.m3u
//	freetv_bg                 — https://raw.githubusercontent.com/Free-TV/IPTV/master/playlists/playlist_bulgaria.m3u8
//
// The retired preset ID is still recognised so that previously saved configs and
// JSON backups report a clear error instead of silently merging an empty list.
const retiredBGScraperID = "bgtv_seirsanduk"

var errBGScraperRetired = errors.New("BG Live TV · Seirsanduk is no longer supported: seirsanduk.online now requires a paid login (iptvbulgaria.net) and no longer exposes free HLS links — enable the \"iptv-org BG\" playlist instead")

// IsRetiredExtraSource reports whether a preset id refers to a retired source.
func IsRetiredExtraSource(id string) bool {
	return id == retiredBGScraperID
}

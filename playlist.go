package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/bluenviron/gohlslib/v2/pkg/playlist"
	"net/url"
	"sort"
)

type variant struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type movie struct {
	variants []variant
	urls     []string
	initURL  string
	manifest []byte
}

func parse(data []byte, base *url.URL) (movie, error) {
	var m movie
	fail := func(msg string) (movie, error) { return movie{}, errors.New(msg) }
	if !bytes.HasPrefix(data, []byte("#EXTM3U")) {
		return fail("expected an HLS playlist (.m3u8)")
	}
	if bytes.Count(data, []byte("#EXT-X-MAP:")) > 1 || bytes.Contains(data, []byte("#EXT-X-SESSION-KEY:")) {
		return fail("multiple initialization maps and protected playlists aren't supported")
	}
	parsed, err := playlist.Unmarshal(data)
	if err != nil {
		return fail("cannot parse this HLS playlist")
	}
	resolve := func(raw string) string {
		u, err := base.Parse(raw)
		if err != nil || !validURL(u) {
			return ""
		}
		return u.String()
	}
	switch p := parsed.(type) {
	case *playlist.Multivariant:
		sort.SliceStable(p.Variants, func(i, j int) bool { return p.Variants[i].Bandwidth > p.Variants[j].Bandwidth })
		for _, v := range p.Variants {
			if v.Audio != "" || v.Video != "" {
				continue
			}
			if u := resolve(v.URI); u != "" {
				m.variants = append(m.variants, variant{fmt.Sprintf("%s  %.2f Mbps", v.Resolution, float64(v.Bandwidth)/1e6), u})
			}
		}
		if len(m.variants) == 0 {
			return fail("choose a stream with audio and video together")
		}
	case *playlist.Media:
		if !p.Endlist || len(p.Segments) == 0 {
			return fail("only completed on-demand playlists are supported")
		}
		if p.Map != nil {
			m.initURL = resolve(p.Map.URI)
			if p.Map.ByteRangeLength != nil || m.initURL == "" {
				return fail("unsupported initialization map")
			}
			p.Map.URI = "init"
		}
		for i, s := range p.Segments {
			if s.Key != nil || s.ByteRangeLength != nil || s.Gap || len(s.Parts) > 0 || s.Duration <= 0 {
				return fail("use unencrypted, complete segments without byte ranges")
			}
			u := resolve(s.URI)
			if u == "" {
				return fail("invalid segment URL")
			}
			m.urls = append(m.urls, u)
			s.URI = fmt.Sprintf("part/%d", i)
		}
		// Only emit a finite playlist whose resource URLs point back to this session.
		p.Parts = nil
		p.PreloadHint = nil
		p.RenditionReport = nil
		m.manifest, err = p.Marshal()
		if err != nil {
			return fail("could not prepare playlist")
		}
	default:
		return fail("unsupported playlist")
	}
	return m, nil
}

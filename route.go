package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

type adapter struct {
	Name  string `json:"name"`
	IP    string `json:"ip"`
	index int
}

func adapters() []adapter {
	out := []adapter{{Name: "System default"}}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
				out = append(out, adapter{iface.Name, ip.String(), iface.Index})
			}
		}
	}
	return out
}

func getAdapters(ips []string) ([]adapter, error) {
	if len(ips) < 1 || len(ips) > 2 {
		return nil, errors.New("choose one or two paths")
	}
	available := adapters()
	var out []adapter
	for _, ip := range ips {
		for _, a := range available {
			if a.IP == ip {
				out = append(out, a)
				break
			}
		}
	}
	if len(out) != len(ips) {
		return nil, errors.New("network changed, reload to refresh the list")
	}
	if len(out) == 2 && (out[0].index == out[1].index || out[0].index == 0 || out[1].index == 0) {
		return nil, errors.New("choose two different adapters")
	}
	return out, nil
}

// Validate the actual destination at dial time, including redirects and media URIs.
func public(ip netip.Addr) bool {
	return ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip) && ip.As4()[0] != 0 && ip.As4()[0] < 224 &&
		!netip.MustParsePrefix("198.18.0.0/15").Contains(ip)
}

func clientFor(a adapter) *http.Client {
	d := net.Dialer{Timeout: 6 * time.Second}
	if a.IP != "" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(a.IP)}
		pin(&d, a.index)
	}
	tr := &http.Transport{MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 6 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
			if err != nil {
				return nil, err
			}
			last := errors.New("no public IPv4 destination")
			for _, ip := range ips {
				ip = ip.Unmap()
				if !public(ip) {
					continue
				}
				c, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
				if err == nil {
					return c, nil
				}
				last = err
			}
			return nil, last
		}}
	return &http.Client{Transport: tr, Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || !validURL(req.URL) {
			return errors.New("invalid redirect")
		}
		return nil
	}}
}

func validURL(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

const maxSegment = 24 << 20

func download(ctx context.Context, c *http.Client, raw string, limit int64, count func(int)) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil || !validURL(req.URL) {
		return nil, nil, errors.New("enter a public HTTP or HTTPS playlist URL")
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, nil, errors.New("could not reach source on selected network")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, nil, fmt.Errorf("source returned HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, nil, errors.New("source exceeds size limit")
	}
	var r io.Reader = io.LimitReader(res.Body, limit+1)
	if count != nil {
		r = io.TeeReader(r, counter(count))
	}
	data, err := io.ReadAll(r)
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, nil, errors.New("empty, interrupted or oversized response")
	}
	return data, res.Request.URL, nil
}

type counter func(int)

func (c counter) Write(b []byte) (int, error) { c(len(b)); return len(b), nil }

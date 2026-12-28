package main

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rateLimiter: a bucket of "number" requests per key (token or address), which
// refills continuously over "period", one minute if it is zero. Specific to each instance of the server, reset
// on restart.
type rateLimiter struct {
	sync.Mutex
	number  int
	period  time.Duration
	buckets map[string]bucket
}

type bucket struct {
	left float64
	seen time.Time
}

// take returns 0 if the request is allowed, otherwise the time to wait.
func (l *rateLimiter) take(key string, t time.Time) time.Duration {
	l.Lock()
	defer l.Unlock()
	if l.buckets == nil {
		l.buckets = map[string]bucket{}
	}
	period := l.period
	if period == 0 {
		period = time.Minute
	}
	if len(l.buckets) > 10_000 { // after one period, a bucket is full: forgetting it changes nothing
		for c, r := range l.buckets {
			if t.Sub(r.seen) > period {
				delete(l.buckets, c)
			}
		}
	}
	full := float64(l.number)
	r, known := l.buckets[key]
	if !known {
		r = bucket{full, t}
	}
	r.left = min(full, r.left+t.Sub(r.seen).Seconds()/period.Seconds()*full)
	r.seen = t
	wait := time.Duration(0)
	if r.left >= 1 {
		r.left--
	} else {
		wait = time.Duration((1 - r.left) / full * float64(period))
	}
	l.buckets[key] = r
	return wait
}

func (a *API) allowRate(w http.ResponseWriter, l *rateLimiter, key string) bool {
	wait := l.take(key, time.Now())
	if wait == 0 {
		return true
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	writeErrorCode(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
	return false
}

// rateLimited protects by IP address the routes without a token or that are costly.
func (a *API) rateLimited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.allowRate(w, &a.ipLimit, clientAddress(r, a.config.Proxies)) {
			next(w, r)
		}
	}
}

// clientAddress trusts X-Forwarded-For only if it comes from a declared proxy, and
// keeps the last address that is not itself a proxy.
func clientAddress(r *http.Request, proxies []netip.Prefix) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	steps := append(strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ","), host)
	last := host
	for i := len(steps) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(steps[i]))
		if err != nil {
			break
		}
		ip = ip.Unmap()
		last = ip.String()
		if ip.Is6() { // a subscriber has a whole /64
			p, _ := ip.Prefix(64)
			last = p.String()
		}
		proxy := false
		for _, p := range proxies {
			proxy = proxy || p.Contains(ip)
		}
		if !proxy {
			break
		}
	}
	return last
}

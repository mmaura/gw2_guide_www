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

// limites : une réserve de « nombre » demandes par clé (jeton ou adresse), qui
// se remplit en continu sur « periode », une minute si elle est nulle. Propre à chaque exemplaire du serveur, remise à
// zéro au redémarrage.
type limites struct {
	sync.Mutex
	nombre   int
	periode  time.Duration
	reserves map[string]reserve
}

type reserve struct {
	reste float64
	vue   time.Time
}

// prendre rend 0 si la demande est permise, sinon le temps à attendre.
func (l *limites) prendre(cle string, t time.Time) time.Duration {
	l.Lock()
	defer l.Unlock()
	if l.reserves == nil {
		l.reserves = map[string]reserve{}
	}
	periode := l.periode
	if periode == 0 {
		periode = time.Minute
	}
	if len(l.reserves) > 10_000 { // après une période, une réserve est pleine : l'oublier ne change rien
		for c, r := range l.reserves {
			if t.Sub(r.vue) > periode {
				delete(l.reserves, c)
			}
		}
	}
	plein := float64(l.nombre)
	r, connu := l.reserves[cle]
	if !connu {
		r = reserve{plein, t}
	}
	r.reste = min(plein, r.reste+t.Sub(r.vue).Seconds()/periode.Seconds()*plein)
	r.vue = t
	attente := time.Duration(0)
	if r.reste >= 1 {
		r.reste--
	} else {
		attente = time.Duration((1 - r.reste) / plein * float64(periode))
	}
	l.reserves[cle] = r
	return attente
}

func (a *API) permis(w http.ResponseWriter, l *limites, cle string) bool {
	attente := l.prendre(cle, time.Now())
	if attente == 0 {
		return true
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(attente.Seconds())+1))
	erreurCode(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
	return false
}

// limite protège par adresse IP les routes sans jeton ou coûteuses.
func (a *API) limite(suite http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.permis(w, &a.limiteIP, adresseClient(r, a.config.Proxys)) {
			suite(w, r)
		}
	}
}

// adresseClient ne croit X-Forwarded-For que s'il vient d'un proxy déclaré, et
// retient la dernière adresse qui n'est pas elle-même un proxy.
func adresseClient(r *http.Request, proxys []netip.Prefix) string {
	hote, _, _ := net.SplitHostPort(r.RemoteAddr)
	etapes := append(strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ","), hote)
	derniere := hote
	for i := len(etapes) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(etapes[i]))
		if err != nil {
			break
		}
		ip = ip.Unmap()
		derniere = ip.String()
		if ip.Is6() { // un abonné dispose de tout un /64
			p, _ := ip.Prefix(64)
			derniere = p.String()
		}
		proxy := false
		for _, p := range proxys {
			proxy = proxy || p.Contains(ip)
		}
		if !proxy {
			break
		}
	}
	return derniere
}

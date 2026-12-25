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

// limites : une réserve d'une minute de demandes par clé (jeton ou adresse),
// qui se remplit en continu. Propre à chaque exemplaire du serveur, remise à
// zéro au redémarrage.
type limites struct {
	sync.Mutex
	parMinute int
	reserves  map[string]reserve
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
	if len(l.reserves) > 10_000 { // après une minute, une réserve est pleine : l'oublier ne change rien
		for c, r := range l.reserves {
			if t.Sub(r.vue) > time.Minute {
				delete(l.reserves, c)
			}
		}
	}
	plein := float64(l.parMinute)
	r, connu := l.reserves[cle]
	if !connu {
		r = reserve{plein, t}
	}
	r.reste = min(plein, r.reste+t.Sub(r.vue).Minutes()*plein)
	r.vue = t
	attente := time.Duration(0)
	if r.reste >= 1 {
		r.reste--
	} else {
		attente = time.Duration((1 - r.reste) / plein * float64(time.Minute))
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
	erreurCode(w, http.StatusTooManyRequests, "debit", "trop de demandes, réessayer plus tard")
	return false
}

// limite protège les routes sans jeton, par adresse IP.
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

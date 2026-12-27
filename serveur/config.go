package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config vient des variables d'environnement, décrites dans LISEZMOI.md.
type Config struct {
	Ecoute        string
	Donnees       string
	Origines      []string
	CommandeEI    []string
	DelaiEI       time.Duration
	EssaisMax     int
	Reessai       time.Duration
	TailleMax     int64
	TailleMaxBrut int64
	EnvoisParMin  int
	Tolerance     time.Duration
	Bail          time.Duration

	BD            string // adresse PostgreSQL, mot de passe compris : ne jamais l'afficher
	APIGW2        string
	DureeSite     time.Duration
	DureeAppareil time.Duration
	DemandesParIP int
	Proxys        []netip.Prefix
	SMTP          ConfigSMTP

	// Safeguards against abuse, see safeguards.go.
	UploadQuotaCount   int
	UploadQuotaSize    int64
	UploadQuotaPeriod  time.Duration
	MaxDevices         int
	QueueMaxPerAccount int
	QueueMaxTotal      int
	MinFreeSpace       int64
	AccountHashSecret  []byte // never log it

	InitialAccount *InitialAccount // nil unless configured, see initial_account.go
}

// liste lit des valeurs séparées par des virgules.
func liste(nom string) (l []string) {
	for _, v := range strings.Split(os.Getenv(nom), ",") {
		if v = strings.TrimSpace(v); v != "" {
			l = append(l, v)
		}
	}
	return
}

func lireConfig() (Config, error) {
	var erreur error
	texte := func(nom, defaut string) string {
		if v := os.Getenv(nom); v != "" {
			return v
		}
		return defaut
	}
	entier := func(nom string, defaut int) int {
		v := os.Getenv(nom)
		if v == "" {
			return defaut
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			erreur = fmt.Errorf("%s : nombre entier positif attendu", nom)
		}
		return n
	}
	c := Config{
		Ecoute:        texte("LISTEN_ADDR", "127.0.0.1:8787"),
		Donnees:       texte("DATA_DIR", "donnees"),
		CommandeEI:    strings.Fields(texte("EI_COMMAND", "dotnet /opt/ei/GuildWars2EliteInsights-CLI.dll")),
		DelaiEI:       time.Duration(entier("EI_TIMEOUT_SECONDS", 300)) * time.Second,
		EssaisMax:     entier("EI_MAX_ATTEMPTS", 3),
		Reessai:       time.Duration(entier("EI_RETRY_SECONDS", 30)) * time.Second,
		TailleMax:     int64(entier("LOG_MAX_SIZE_MB", 64)) << 20,
		TailleMaxBrut: int64(entier("LOG_MAX_RAW_SIZE_MB", 512)) << 20,
		EnvoisParMin:  entier("LOG_UPLOADS_PER_MINUTE", 60),
		Tolerance:     time.Duration(entier("FIGHT_TOLERANCE_SECONDS", 10)) * time.Second,
		Bail:          time.Minute,
		BD:            os.Getenv("DATABASE_URL"),
		APIGW2:        strings.TrimSuffix(texte("GW2_API_URL", "https://api.guildwars2.com"), "/"),
		DureeSite:     time.Duration(entier("SITE_TOKEN_DAYS", 30)) * 24 * time.Hour,
		DureeAppareil: time.Duration(entier("DEVICE_TOKEN_DAYS", 30)) * 24 * time.Hour,
		DemandesParIP: entier("REQUESTS_PER_MINUTE", 20),

		UploadQuotaCount:   entier("UPLOAD_QUOTA_COUNT", 300),
		UploadQuotaSize:    int64(entier("UPLOAD_QUOTA_SIZE_MB", 2048)) << 20,
		UploadQuotaPeriod:  time.Duration(entier("UPLOAD_QUOTA_HOURS", 24)) * time.Hour,
		MaxDevices:         entier("MAX_DEVICES", 5),
		QueueMaxPerAccount: entier("QUEUE_MAX_PER_ACCOUNT", 300),
		QueueMaxTotal:      entier("QUEUE_MAX_TOTAL", 2000),
		MinFreeSpace:       int64(entier("MIN_FREE_SPACE_GB", 20)) << 30,
		AccountHashSecret:  []byte(strings.TrimSpace(os.Getenv("ACCOUNT_HASH_SECRET"))),
	}
	for _, o := range liste("ALLOWED_ORIGINS") {
		c.Origines = append(c.Origines, strings.TrimSuffix(o, "/"))
	}
	// The site calls the API from its own address: SITE_URL is enough for it.
	if site := os.Getenv("SITE_URL"); len(c.Origines) == 0 && site != "" {
		origin, err := siteOrigin(site)
		if err != nil {
			erreur = err
		} else {
			c.Origines = []string{origin}
		}
	}
	for _, p := range liste("TRUSTED_PROXIES") {
		reseau, err := netip.ParsePrefix(p)
		if err != nil {
			erreur = errors.New("TRUSTED_PROXIES : réseaux attendus, comme 10.42.0.0/16")
		}
		c.Proxys = append(c.Proxys, reseau)
	}
	if f := os.Getenv("DATABASE_URL_FILE"); f != "" {
		contenu, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("DATABASE_URL_FILE : %w", err)
		}
		c.BD = strings.TrimSpace(string(contenu))
	}
	if f := os.Getenv("ACCOUNT_HASH_SECRET_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("ACCOUNT_HASH_SECRET_FILE : %w", err)
		}
		c.AccountHashSecret = []byte(strings.TrimSpace(string(content)))
	}
	if f := os.Getenv("INITIAL_ACCOUNT_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("INITIAL_ACCOUNT_FILE : %w", err)
		}
		c.InitialAccount = parseInitialAccount(string(content))
	}
	var errSMTP error
	c.SMTP, errSMTP = lireConfigSMTP(entier("SMTP_PORT", 587))
	erreur = errors.Join(erreur, errSMTP)
	if erreur == nil && c.BD == "" {
		erreur = errors.New("DATABASE_URL ou DATABASE_URL_FILE est nécessaire")
	}
	// Without it, blocked accounts would not be recognized.
	if erreur == nil && len(c.AccountHashSecret) < minHashSecret {
		erreur = fmt.Errorf("ACCOUNT_HASH_SECRET_FILE ou ACCOUNT_HASH_SECRET est nécessaire : %d caractères tirés au hasard, au moins", minHashSecret)
	}
	if erreur == nil && c.UploadQuotaSize < c.TailleMax {
		erreur = errors.New("UPLOAD_QUOTA_SIZE_MB ne peut pas être inférieur à LOG_MAX_SIZE_MB")
	}
	if erreur == nil && len(c.CommandeEI) == 0 {
		erreur = fmt.Errorf("EI_COMMAND est vide")
	}
	if erreur != nil {
		return c, erreur
	}
	// EI est lancé depuis un autre dossier : les chemins doivent être absolus.
	var err error
	c.Donnees, err = filepath.Abs(c.Donnees)
	return c, err
}

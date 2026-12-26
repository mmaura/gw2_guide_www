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
	Guildes       []string // identifiants admis à se connecter par le site
	DureeSite     time.Duration
	DureeAppareil time.Duration
	DemandesParIP int
	Proxys        []netip.Prefix
	SMTP          ConfigSMTP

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
		Ecoute:        texte("ECOUTE", "127.0.0.1:8787"),
		Donnees:       texte("DONNEES", "donnees"),
		CommandeEI:    strings.Fields(texte("EI_COMMANDE", "dotnet /opt/ei/GuildWars2EliteInsights-CLI.dll")),
		DelaiEI:       time.Duration(entier("EI_DELAI_S", 300)) * time.Second,
		EssaisMax:     entier("EI_ESSAIS_MAX", 3),
		Reessai:       time.Duration(entier("EI_REESSAI_S", 30)) * time.Second,
		TailleMax:     int64(entier("LOG_TAILLE_MAX_MO", 64)) << 20,
		TailleMaxBrut: int64(entier("LOG_TAILLE_BRUTE_MAX_MO", 512)) << 20,
		EnvoisParMin:  entier("LOG_ENVOIS_PAR_MIN", 60),
		Tolerance:     time.Duration(entier("COMBAT_TOLERANCE_S", 10)) * time.Second,
		Bail:          time.Minute,
		BD:            os.Getenv("BD_ADRESSE"),
		APIGW2:        strings.TrimSuffix(texte("API_GW2", "https://api.guildwars2.com"), "/"),
		DureeSite:     time.Duration(entier("JETON_SITE_JOURS", 30)) * 24 * time.Hour,
		DureeAppareil: time.Duration(entier("JETON_APPAREIL_JOURS", 30)) * 24 * time.Hour,
		DemandesParIP: entier("DEMANDES_PAR_MIN", 20),
	}
	for _, o := range liste("ORIGINES") {
		c.Origines = append(c.Origines, strings.TrimSuffix(o, "/"))
	}
	for _, g := range liste("GUILDES") {
		c.Guildes = append(c.Guildes, strings.ToUpper(g))
	}
	for _, p := range liste("PROXYS") {
		reseau, err := netip.ParsePrefix(p)
		if err != nil {
			erreur = errors.New("PROXYS : réseaux attendus, comme 10.42.0.0/16")
		}
		c.Proxys = append(c.Proxys, reseau)
	}
	if f := os.Getenv("BD_FICHIER"); f != "" {
		contenu, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("BD_FICHIER : %w", err)
		}
		c.BD = strings.TrimSpace(string(contenu))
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
		erreur = errors.New("BD_ADRESSE ou BD_FICHIER est nécessaire")
	}
	if erreur == nil && len(c.CommandeEI) == 0 {
		erreur = fmt.Errorf("EI_COMMANDE est vide")
	}
	if erreur != nil {
		return c, erreur
	}
	// EI est lancé depuis un autre dossier : les chemins doivent être absolus.
	var err error
	c.Donnees, err = filepath.Abs(c.Donnees)
	return c, err
}

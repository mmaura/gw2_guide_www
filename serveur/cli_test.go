package main

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// setLocale sets the three variables that choose the language of a command.
func setLocale(t *testing.T, all, messages, lang string) {
	t.Setenv("LC_ALL", all)
	t.Setenv("LC_MESSAGES", messages)
	t.Setenv("LANG", lang)
}

func TestCommandLanguage(t *testing.T) {
	for _, c := range []struct{ all, messages, lang, want string }{
		{"", "", "", "fr"},
		{"", "", "C", "fr"},
		{"", "", "en_GB.UTF-8", "en"},
		{"", "", "fr_FR.UTF-8", "fr"},
		{"", "", "de_DE.UTF-8", "fr"},
		{"C", "", "en_GB.UTF-8", "fr"},
		{"fr_FR.UTF-8", "en_US.UTF-8", "en_GB.UTF-8", "fr"},
		{"en_US.UTF-8", "", "fr_FR.UTF-8", "en"},
		{"", "en_US.UTF-8", "fr_FR.UTF-8", "en"},
		{"", "fr_FR.UTF-8", "en_GB.UTF-8", "fr"},
	} {
		setLocale(t, c.all, c.messages, c.lang)
		if got := commandLanguage(); got != c.want {
			t.Errorf("LC_ALL=%q LC_MESSAGES=%q LANG=%q: %s, want %s", c.all, c.messages, c.lang, got, c.want)
		}
	}
}

// The help follows the language, command names excepted.
func TestHelp(t *testing.T) {
	for language, want := range map[string][]string{
		"fr": {"Erreur : commande inconnue\nUsage :\n", "lance le serveur", "<nom ou numéro>"},
		"en": {"Error: unknown command\nUsage:\n", "start the server", "<name or number>"},
	} {
		err := run([]string{"serve", "extra"}, language)
		if err == nil {
			t.Fatal("no error for an unknown command")
		}
		text := localize(language, wrapError(err, "cli.error"))
		for _, part := range append(want, "historique account unblock", "historique log retry-failed") {
			if !strings.Contains(text, part) {
				t.Errorf("%s: %q missing in %q", language, part, text)
			}
		}
	}
}

// The log of the server gets English, causes and lists included.
func TestLocalizedErrors(t *testing.T) {
	err := error(errorList{
		newError("cli.error.positiveInteger", "name", "MAX_DEVICES"),
		wrapError(fs.ErrNotExist, "cli.error.variable", "name", "SMTP_PASSWORD_FILE"),
	})
	const english = "MAX_DEVICES: positive whole number expected\nSMTP_PASSWORD_FILE: file does not exist"
	const french = "MAX_DEVICES : nombre entier positif attendu\nSMTP_PASSWORD_FILE : file does not exist"
	// Twice: wording an error must not change it.
	for range 2 {
		if got := err.Error(); got != english {
			t.Errorf("Error: %q", got)
		}
		if got := localize("fr", err); got != french {
			t.Errorf("French: %q", got)
		}
	}
	if !errors.Is(wrapError(fs.ErrNotExist, "cli.error"), fs.ErrNotExist) {
		t.Error("the cause is lost")
	}
}

package main

import (
	"embed"
	"encoding/json"
	"os"
	"slices"
	"strings"
)

// Texts shown by the server, one catalogue per language (memoire/conventions.md).

//go:embed i18n/*.json
var catalogueFiles embed.FS

// defaultLanguage is also the one of accounts created before the choice existed.
const defaultLanguage = "fr"

// catalogues gives, for each known language, its sentences by key.
var catalogues = map[string]map[string]string{defaultLanguage: readCatalogue(defaultLanguage), "en": readCatalogue("en")}

func readCatalogue(language string) (texts map[string]string) {
	content, err := catalogueFiles.ReadFile("i18n/" + language + ".json")
	if err == nil {
		err = json.Unmarshal(content, &texts)
	}
	if err != nil {
		panic(err) // embedded files: only a broken build gets here
	}
	return texts
}

func knownLanguage(language string) bool { return catalogues[language] != nil }

// translate fills the {name} parameters of a sentence, given as name and value pairs.
func translate(language, key string, parameters ...string) string {
	for i := 0; i < len(parameters); i += 2 {
		parameters[i] = "{" + parameters[i] + "}"
	}
	// In one pass: a value that looks like a parameter stays as it is.
	return strings.NewReplacer(parameters...).Replace(catalogues[language][key])
}

// commandLanguage follows the locale of who runs a command: the first of these
// variables that is not empty.
func commandLanguage() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale := os.Getenv(name); locale != "" {
			if strings.HasPrefix(locale, "en") {
				return "en"
			}
			break
		}
	}
	return defaultLanguage
}

// localError is a failure a command can show in the language of who runs it.
// Its Error text is in English, for the log of the server.
type localError struct {
	key        string
	parameters []string // name and value pairs
	cause      error    // fills {cause}
}

func newError(key string, parameters ...string) error {
	return &localError{key: key, parameters: parameters}
}

func wrapError(cause error, key string, parameters ...string) error {
	return &localError{key, parameters, cause}
}

func (e *localError) Error() string { return localize("en", e) }

func (e *localError) Unwrap() error { return e.cause }

// errorList holds several failures, one per line.
type errorList []error

func (l errorList) Error() string { return localize("en", l) }

// localize words an error in a language. A technical cause stays as it is.
func localize(language string, err error) string {
	switch e := err.(type) {
	case *localError:
		parameters := slices.Clone(e.parameters) // translate changes them
		if e.cause != nil {
			parameters = append(parameters, "cause", localize(language, e.cause))
		}
		return translate(language, e.key, parameters...)
	case errorList:
		lines := make([]string, len(e))
		for i, one := range e {
			lines[i] = localize(language, one)
		}
		return strings.Join(lines, "\n")
	}
	return err.Error()
}

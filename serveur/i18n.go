package main

import (
	"embed"
	"encoding/json"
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

package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Both languages have the same keys and the same parameters, and every key is used.
func TestCatalogues(t *testing.T) {
	reference := catalogues[defaultLanguage]
	parameters := func(text string) []string {
		found := regexp.MustCompile(`\{[a-z]+\}`).FindAllString(text, -1)
		slices.Sort(found)
		return slices.Compact(found)
	}
	for language, texts := range catalogues {
		if got, want := slices.Sorted(maps.Keys(texts)), slices.Sorted(maps.Keys(reference)); !slices.Equal(got, want) {
			t.Errorf("%s, keys: %v, want %v", language, got, want)
		}
		for key, text := range texts {
			if text == "" {
				t.Errorf("%s, %s: empty", language, key)
			}
			if got, want := parameters(text), parameters(reference[key]); !slices.Equal(got, want) {
				t.Errorf("%s, %s, parameters: %v, want %v", language, key, got, want)
			}
		}
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		code.Write(content)
	}
	for key := range reference {
		if !strings.Contains(code.String(), `"`+key+`"`) {
			t.Errorf("unused key: %s", key)
		}
	}
}

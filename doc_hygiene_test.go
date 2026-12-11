package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDocHygieneNoLegacyAPIHostOrSKTokens(t *testing.T) {
	forbiddenHost := regexp.MustCompile(`api\.syschecks\.[a-zA-Z0-9.-]+`)
	forbiddenTok := regexp.MustCompile(`\bsk_[A-Za-z0-9_]+`)

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if path == "doc_hygiene_test.go" {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".go", ".md", ".yml", ".yaml", ".json", ".sh":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if m := forbiddenHost.FindString(text); m != "" {
			t.Errorf("%s contains forbidden API host %q (use https://syschecks.com)", path, m)
		}
		if m := forbiddenTok.FindString(text); m != "" {
			t.Errorf("%s contains forbidden sk_ token placeholder %q (use pat_...)", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
}

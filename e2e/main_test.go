package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRequiredBrowserSpecs(t *testing.T) {
	files, err := filepath.Glob("*.spec.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		files[i] = "e2e/" + files[i]
	}
	if err = verifySpecs(files); err != nil {
		t.Fatal(err)
	}
	for i, file := range files {
		if err := verifySpecs(slices.Delete(slices.Clone(files), i, i+1)); err == nil {
			t.Fatal("missing", file)
		}
		renamed := slices.Clone(files)
		renamed[i] = "e2e/unregistered.spec.mjs"
		if err := verifySpecs(renamed); err == nil {
			t.Fatal("renamed", file)
		}
	}
}

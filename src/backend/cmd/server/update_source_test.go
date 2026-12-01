package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenUpdateRegularReadsRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	file, info, err := openUpdateRegular(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if !info.Mode().IsRegular() {
		t.Fatalf("opened metadata mode = %s, want regular", info.Mode())
	}
}

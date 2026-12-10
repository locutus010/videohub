package main

import (
	"os"
	"strings"
	"testing"
)

func TestCheckWritableOK(t *testing.T) {
	dir := t.TempDir()
	if err := checkWritable(dir); err != nil {
		t.Fatalf("beschreibbarer Ordner gemeldet: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("Testdatei nicht aufgeräumt: %v", entries)
	}
}

func TestCheckWritableExplainsFix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root darf überall schreiben")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	err := checkWritable(dir)
	if err == nil {
		t.Fatal("schreibgeschützter Ordner nicht erkannt")
	}
	msg := err.Error()
	for _, want := range []string{dir, "nicht beschreibbar", "chown", "UID"} {
		if !strings.Contains(msg, want) {
			t.Errorf("Meldung %q enthält nicht %q", msg, want)
		}
	}
}

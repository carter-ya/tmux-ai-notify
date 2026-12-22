package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A directory can become temporarily invalid without changing install.json.
// Exercise both validation on first load and a later read of a cached index.
func TestCodexTitlesRetryAfterHomeFailure(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	extra := filepath.Join(home, "extra")
	launcherRun(t, "add", "local-codex", "--home", extra)

	const duplicate = "11111111-1111-7111-8111-111111111111"
	const unique = "22222222-2222-7222-8222-222222222222"
	const common = `{"id":"` + duplicate + `","thread_name":"ambiguous"}`
	primary := filepath.Join(filepath.Dir(paths["codex"]), "session_index.jsonl")
	put(t, primary, common)
	put(t, filepath.Join(extra, "session_index.jsonl"), common+"\n"+`{"id":"`+unique+`","thread_name":"extra title"}`)

	var titles codexTitles
	for i, phase := range []string{"load manifest", "refresh cached indexes"} {
		cached := titles.indexes[primary]
		// A regular file in place of the directory also fails on hosts where
		// chmod(000) does not reliably deny reads.
		if err := os.Rename(extra, extra+".saved"); err != nil {
			t.Fatal(err)
		}
		put(t, extra, "temporarily unavailable")
		for poll := 0; poll < 2; poll++ {
			titles.load()
			if titles.lookup(duplicate) != "" || titles.lookup(unique) != "" {
				t.Fatalf("%s: guessed a match from an incomplete set of homes", phase)
			}
			if i == 1 && (cached == nil || titles.indexes[primary] != cached || titles.record == nil) {
				t.Fatal("transient index failure discarded the validated registry or primary cache")
			}
		}
		if err := os.Remove(extra); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(extra+".saved", extra); err != nil {
			t.Fatal(err)
		}
		titles.load()
		if i == 1 && titles.indexes[primary] != cached {
			t.Fatal("re-read registry on recovery despite unchanged install.json")
		}
		if titles.lookup(duplicate) != "" || titles.lookup(unique) != "extra title" {
			t.Fatalf("%s: indexes not restored on next refresh", phase)
		}
	}
}

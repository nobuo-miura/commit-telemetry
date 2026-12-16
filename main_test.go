package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nobuo-miura/commit-telemetry/internal/card"
)

func TestRunRejectsInvalidInput(t *testing.T) {
	tests := []struct{ name, user, cards, publicOnly, token string }{
		{"ユーザー名なし", "", "", "", "dummy"},
		{"トークンなし", "octocat", "", "", ""},
		{"存在しないカード", "octocat", "unknown", "", "dummy"},
		{"公開分だけにするカードが存在しない", "octocat", "", "unknown", "dummy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := run(t.Context(), tt.user, t.TempDir(), tt.cards, tt.publicOnly, tokens{counts: tt.token}); err == nil {
				t.Error("エラーにならない")
			}
		})
	}
}

func itemsOf(t *testing.T, cards []card.Card) []item {
	t.Helper()
	items := make([]item, len(cards))
	for i, c := range cards {
		items[i].card = c
	}
	return items
}

func TestWriteCreatesOnlySelectedCards(t *testing.T) {
	cards, err := card.Select("monthly,activity")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "dist")
	if err := write(itemsOf(t, cards), out); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if want := []string{"activity.svg", "monthly.svg"}; !slices.Equal(got, want) {
		t.Errorf("出力されたファイル = %v, want %v", got, want)
	}
}

func TestWriteFailureKeepsExistingCards(t *testing.T) {
	cards, err := card.Select("activity,monthly")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	existing := filepath.Join(out, "activity.svg")
	if err := os.WriteFile(existing, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(out, "monthly.svg"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := write(itemsOf(t, cards), out); err == nil {
		t.Fatal("エラーにならない")
	}
	if got, err := os.ReadFile(existing); err != nil || string(got) != "old" {
		t.Errorf("既存のカードが変わった: %q, %v", got, err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("一時ファイルが残っている: %v", entries)
	}
}

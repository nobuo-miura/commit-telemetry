package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nobuo-miura/commit-telemetry/internal/card"
)

func TestRunRejectsInvalidInput(t *testing.T) {
	// どのケースも GitHub API を呼ぶ前に失敗する。ダミートークンによる通信エラーと区別するため、エラーの内容も確かめる
	tests := []struct{ name, user, cards, publicOnly, accent, token, want string }{
		{"ユーザー名なし", "", "", "", "", "dummy", "-user is required"},
		{"トークンなし", "octocat", "", "", "", "", "GITHUB_TOKEN environment variable is not set"},
		{"存在しないカード", "octocat", "unknown", "", "", "dummy", `unknown card "unknown"`},
		{"公開分だけにするカードが存在しない", "octocat", "", "unknown", "", "dummy", `-public-only: unknown card "unknown"`},
		{"差し色の形式が誤り", "octocat", "", "", "gold", "dummy", `-accent: invalid accent color "gold"`},
		{"差し色のカードが存在しない", "octocat", "", "", "unknown=#5cc3d6", "dummy", `-accent: unknown card "unknown"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(t.Context(), tt.user, t.TempDir(), tt.cards, tt.publicOnly, tt.accent, tokens{counts: tt.token})
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q で始まるエラー", err, tt.want)
			}
		})
	}
}

func itemsOf(t *testing.T, cards []card.Card) []item {
	t.Helper()
	items := make([]item, len(cards))
	for i, c := range cards {
		items[i].card, items[i].theme = c, card.DefaultTheme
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

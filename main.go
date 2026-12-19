// commit-telemetry は GitHub の統計値をSVGカードとして出力する。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"

	"github.com/nobuo-miura/commit-telemetry/internal/card"
	"github.com/nobuo-miura/commit-telemetry/internal/github"
	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func main() {
	user := flag.String("user", "", "GitHub username (required)")
	out := flag.String("out", "dist", "output directory for the SVG files")
	names := flag.String("cards", "", "comma-separated cards to write (default all: "+card.Names()+")")
	publicOnly := flag.String("public-only", "", `comma-separated cards that exclude private repositories, or "all"`)
	accent := flag.String("accent", "", `accent color as a hex code such as "#5cc3d6", or per card such as "monthly=#5cc3d6,activity=#6fcf97" (default gold)`)
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	tokens := tokens{counts: os.Getenv("GITHUB_TOKEN"), languages: os.Getenv("LANGUAGES_TOKEN")}
	if err := run(ctx, *user, *out, *names, *publicOnly, *accent, tokens); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// tokens は統計の読み取りに使うトークン。
type tokens struct {
	counts    string
	languages string // 言語だけに使う。空なら counts を使う
}

func run(ctx context.Context, user, out, names, publicOnly, accent string, tokens tokens) error {
	if user == "" {
		return errors.New("-user is required")
	}
	if tokens.counts == "" {
		return errors.New("GITHUB_TOKEN environment variable is not set")
	}
	accents, err := card.ParseAccents(accent)
	if err != nil {
		return fmt.Errorf("-accent: %w", err)
	}
	cards, err := card.Select(names)
	if err != nil {
		return err
	}
	var public []card.Card
	switch publicOnly {
	case "":
	case "all":
		public = cards
	default:
		if public, err = card.Select(publicOnly); err != nil {
			return fmt.Errorf("-public-only: %w", err)
		}
	}

	items := make([]item, len(cards))
	needs := map[bool]stats.Section{}
	for i, c := range cards {
		only := slices.ContainsFunc(public, func(p card.Card) bool { return p.Name == c.Name })
		items[i] = item{card: c, publicOnly: only, theme: accents.For(c.Name)}
		needs[only] |= c.Needs
	}
	client := github.NewClient(github.DefaultEndpoint, tokens.counts)
	if tokens.languages != "" {
		client.UseForLanguages(tokens.languages)
	}
	for only, sections := range needs {
		s, err := client.Fetch(ctx, user, sections, only)
		if err != nil {
			return err
		}
		for i := range items {
			if items[i].publicOnly == only {
				items[i].stats = s
			}
		}
	}
	return write(items, out)
}

// item は出力するカードと、その描画に使う統計値の組。
type item struct {
	card       card.Card
	publicOnly bool
	theme      card.Theme
	stats      stats.Stats
}

// write は指定したカードすべてを out に書き出す。
// 描画と一時ファイルへの書き込みがすべて成功してから、1枚ずつ置き換える。
// 置き換えの途中で失敗した場合は新旧のカードが混在するが、書きかけのファイルは残らず、再実行で揃う。
func write(items []item, out string) (err error) {
	svgs := make([][]byte, len(items))
	for i, it := range items {
		if svgs[i], err = it.card.Render(it.stats, it.theme); err != nil {
			return fmt.Errorf("render %s: %w", it.card.File(), err)
		}
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}

	temps := make([]string, 0, len(items))
	defer func() {
		// 置き換えが済んだものは残っていないため、失敗時の一時ファイルだけが消える
		for _, name := range temps {
			if e := os.Remove(name); e != nil && !errors.Is(e, fs.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}()
	for i, it := range items {
		path := filepath.Join(out, it.card.File())
		if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		f, err := os.CreateTemp(out, "."+it.card.File()+".*")
		if err != nil {
			return err
		}
		temps = append(temps, f.Name())
		_, werr := f.Write(svgs[i])
		if err := errors.Join(werr, f.Close()); err != nil {
			return err
		}
	}
	for i, it := range items {
		if err := os.Rename(temps[i], filepath.Join(out, it.card.File())); err != nil {
			return fmt.Errorf("replace %s (%d of %d cards updated, run again after fixing): %w", it.card.File(), i, len(items), err)
		}
	}
	return nil
}

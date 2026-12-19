# Commit Telemetry

[English](README.md) | [日本語](README.ja.md)

A GitHub Action that turns your GitHub contributions and language stats into SVG cards. Generate the cards in your profile repository’s workflow and display them in your README. No server required.

<p>
  <img src="docs/monthly.svg" width="99%" alt="Monthly contributions">
  <img src="docs/activity.svg" width="49%" alt="Activity">
  <img src="docs/languages.svg" width="49%" alt="Language composition">
  <img src="docs/contributions.svg" width="49%" alt="Contributions">
  <img src="docs/breakdown.svg" width="49%" alt="Breakdown">
  <img src="docs/streak.svg" width="49%" alt="Streak">
</p>

The images above are samples made with fictional data.

## Cards

| File | Contents |
| --- | --- |
| `contributions.svg` | Contributions in the last year, split into public and private. Contributions the API does not break down, such as discussions, are shown as `unclassified`. |
| `languages.svg` | Calculates each language’s share of bytes in repositories with language data, then averages those shares with equal weight per repository. The dial shows the top seven languages and the combined share of the rest, with one tick per percentage point. |
| `activity.svg` | Daily contributions over the last 18 weeks. Each column is a week, with Sunday at the top. |
| `monthly.svg` | Contributions per month over the last 12 months, including the current one. Months follow UTC, and `NOW` on the right shows the current month so far. |
| `breakdown.svg` | Contributions in the last year by type: commits, pull requests, issues, reviews, and new repositories. Private contributions the token cannot read, whose type is unknown, are grouped as `PRIVATE`, and contributions without a per-type count, such as discussions, as `OTHER`. |
| `streak.svg` | The current streak of consecutive active days, the longest streak in the last 365 days, and the number of active days. The strip below lays out the last 365 days, with the longest streak in the accent color and the current streak in red. If the current streak began before the last 365 days, the card shows `streak began earlier`, and the longest streak counts all of its days, so it can exceed the number of active days. If the streak continues back to the first day the action can read, the card shows `streak may be longer`, because earlier days are not checked. |

Language statistics cover repositories owned by the target user, excluding forks.

### What the cards make public

Anyone can view SVGs published to a public repository. If GitHub returns private contributions, `contributions.svg` shows the annual private count, and `activity.svg`, `monthly.svg`, and `streak.svg` include them in their daily and monthly counts. In `breakdown.svg`, private contributions of a known type are included in each type’s count, and the rest are shown as `PRIVATE`. The counts depend on your [GitHub profile visibility settings](https://docs.github.com/en/graphql/reference/users#contributionscollection) and on the permissions of the token used to read them. Even if your profile does not show private contributions, activity in private repositories the token can read is included. The built-in `GITHUB_TOKEN` that the action uses for counts can read only the repository running the workflow, but when you [generate the cards locally](#running-locally) with a token such as `gh auth token`, activity in every private repository that token can read is included. To reliably exclude private repositories, use `public-only`.

If the token set in `token` can access private repositories owned by the target user, `languages.svg` includes their languages in the breakdown. The SVGs expose aggregate statistics without repository names. To preview the output before sharing it, [generate the cards locally](#running-locally) or set `branch: ""` in the action and inspect the output in a later step.

## Usage

The action reads statistics from GitHub.com.

### 1. Add a workflow

Add `.github/workflows/stats.yml` to the default branch of your [public profile repository](https://docs.github.com/en/account-and-profile/how-tos/profile-customization/managing-your-profile-readme) (`username/username`). The built-in `GITHUB_TOKEN` needs `contents: write` to publish to the branch used for cards.

This example requires the `v1` tag to be available in `nobuo-miura/commit-telemetry`.

```yaml
name: Update stats cards

on:
  schedule:
    - cron: "17 18 * * *"
  workflow_dispatch:

permissions:
  contents: write

concurrency:
  group: stats-cards

jobs:
  update:
    runs-on: ubuntu-latest
    steps:
      - uses: nobuo-miura/commit-telemetry@v1
        with:
          cards: monthly,activity,languages
```

This example schedules an update for `monthly`, `activity`, and `languages` every day at 18:17 UTC. `concurrency` keeps scheduled and manual runs from writing to the same branch at the same time. If several workflows publish to the same branch, use the same `group` in each.

### 2. Run it once

Open the **Actions** tab, select **Update stats cards**, and click **Run workflow**. After a successful run, the cards are on the `output` branch of the same repository.

### 3. Add the cards to your README

Replace every `USERNAME` in this example with your username and paste it into your profile README. If you set a different `branch`, replace `output` in the URLs as well.

```html
<p>
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/monthly.svg" width="99%" alt="Monthly contributions">
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/activity.svg" width="49%" alt="Activity">
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/languages.svg" width="49%" alt="Language composition">
</p>
```

GitHub disables scheduled workflows in public repositories after 60 days without repository activity. [You can re-enable the workflow from the Actions tab.](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/disable-and-enable-workflows)

## Settings

| Input | Default | Description |
| --- | --- | --- |
| `user` | Repository owner | GitHub username. In an organization-owned repository, set this to an individual account’s username. |
| `cards` | All | Comma-separated cards to write, using the file names without `.svg`. |
| `public-only` | None | Comma-separated cards that exclude private repositories, using the same names as `cards`. Use `all` for every card. |
| `accent` | Gold | Accent color as a hex code, such as `"#5cc3d6"`. You can also set it per card. |
| `token` | `github.token` | Token used to read languages. Contribution counts are always read with the built-in `GITHUB_TOKEN`. |
| `branch` | `output` | Branch to publish the cards to. If empty, the cards are generated but not published. |

Set `branch: ""` to generate the cards without publishing them. You can omit `contents: write` in this mode. Give the action step `id: stats` to access the output directory from a later step in the same job using `${{ steps.stats.outputs.path }}`.

Use a dedicated branch for the cards. The action skips publishing if it generates the same set of SVGs with the same contents. When the set or its contents change, the action replaces the branch history with a single commit containing only the selected cards. If you remove a card from `cards`, its file disappears from the branch the next time the action publishes.

Publishing fails if the target is the default branch or an existing branch whose latest commit lacks this action’s generated marker. If you already use `output` for something else, choose a branch name that does not exist yet.

If a push fails, check that the job has `contents: write` and that the target branch’s protection settings or rulesets allow force pushes. A push can also fail if another run updated the branch first, which protects that update from being overwritten.

### Limiting cards to public data

By default, cards include any private data the action can retrieve. To exclude it from specific cards, list them in `public-only`. In this example, `languages` includes everything the action can retrieve, while `monthly` and `activity` cover public repositories only.

```yaml
        with:
          cards: monthly,activity,languages
          public-only: monthly,activity
```

These cards are labeled `public only`. The `contributions` card shows only the public count, without the public and private split. Contributions that the API does not identify as public, such as discussions, are excluded.

The `breakdown` card shows only the per-type counts confirmed to be in public repositories, without `PRIVATE` or `OTHER`.

When `streak` is public only, every active day in the last 365 days is recounted one by one, which takes more API calls. Earlier days are recounted only while the current streak continues. If you contributed to more than 100 repositories with the same kind of activity on a recounted day, the public count for that day cannot be determined and the run fails.

### Changing the accent color

Use `accent` to replace the gold used for the monthly chart, the activity hexagons, the top language, and other highlights. The hexagon shades are derived from the color you choose. The red used for the annual count and the private box does not change.

```yaml
        with:
          accent: "#5cc3d6"
```

To use different colors per card, list `card=color` pairs separated by commas. In this example, `monthly` is cyan, `activity` is green, and `languages`, which is not named, stays gold.

```yaml
          accent: "monthly=#5cc3d6,activity=#6fcf97"
```

Add one color without a card name to set the color for every card you did not name. In this example, `monthly` is green, while `activity` and `languages` are cyan.

```yaml
          accent: "#5cc3d6,monthly=#6fcf97"
```

In YAML, `#` can start a comment, so wrap the value in quotes. You can also omit the `#`, as in `5cc3d6`.

### Including the languages of private repositories

With the built-in `GITHUB_TOKEN` in a public profile repository, the language card covers public repositories. To include languages from private repositories you own:

1. Create a [fine-grained personal access token](https://github.com/settings/personal-access-tokens/new). Set **Resource owner** to your account and select the private repositories to include. Choose **All repositories** if you want to include every private repository you own. Set repository permissions to read access for **Metadata**.
2. Save it as a secret named `STATS_TOKEN` in your profile repository.
3. Add this line under `with` in the workflow.

```yaml
          token: ${{ secrets.STATS_TOKEN }}
```

The action uses the `token` input only to read languages. Fine-grained personal access tokens can leave some activity out of the counts, so the action reads counts and publishes the cards with the workflow’s built-in `GITHUB_TOKEN`.

## Running locally

Clone this repository, install the Go version in [go.mod](go.mod), and sign in to the [GitHub CLI](https://cli.github.com/). From the repository root, replace `USERNAME` with the GitHub username to look up and run the command below.

```bash
GITHUB_TOKEN=$(gh auth token) go run . -user USERNAME -cards monthly,activity,languages
```

The default output directory is `dist/`. Use `-out` to change it. Omit `-cards` to generate all cards. Use `-public-only` to list the cards that exclude private repositories, and `-accent` to set the accent color. The command overwrites SVGs for the selected cards and leaves other files in the output directory. Run `go run . -h` to list the options.

### Development checks

After making changes, build, test, and lint from the repository root. See the [CI workflow](.github/workflows/ci.yml) for the `golangci-lint` version.

```bash
go build ./...
go test -race ./...
golangci-lint run
```

If you change the card design, regenerate the samples in `docs/` as well. They use fictional data, so no token is needed.

```bash
go run ./internal/sample
```

## Changing the text on the cards

Text is converted to paths so that it looks the same everywhere. The Mincho font contains only the kanji currently in use, so using a new one causes an error. In that case, rebuild the subset from the original font with every character you need.

```bash
uvx --from fonttools pyftsubset ShipporiMinchoB1-ExtraBold.ttf --text="ALL CHARACTERS IN USE" --layout-features= \
  --output-file=internal/card/fonts/ShipporiMinchoB1-ExtraBold-subset.ttf
```

## Credits

- [Shippori Mincho B1](https://github.com/fontdasu/ShipporiMincho) ([SIL Open Font License 1.1](internal/card/fonts/OFL-ShipporiMinchoB1.txt))
- [Geist](https://github.com/vercel/geist-font) ([SIL Open Font License 1.1](internal/card/fonts/OFL-Geist.txt))

## License

[MIT](LICENSE.md), except for the fonts in `internal/card/fonts/`, which are under the SIL Open Font License 1.1.

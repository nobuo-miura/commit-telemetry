# Commit Telemetry

[English](README.md) | [日本語](README.ja.md)

GitHubのコントリビューションや使用言語を、SVGカードにするGitHub Actionです。プロフィールリポジトリのワークフローでカードを生成し、READMEに表示できます。サーバーの用意は不要です。

<p>
  <img src="docs/monthly.svg" width="99%" alt="Monthly contributions">
  <img src="docs/activity.svg" width="49%" alt="Activity">
  <img src="docs/languages.svg" width="49%" alt="Language composition">
  <img src="docs/contributions.svg" width="49%" alt="Contributions">
  <img src="docs/breakdown.svg" width="49%" alt="Breakdown">
  <img src="docs/streak.svg" width="49%" alt="Streak">
</p>

画像は架空のデータで作った見本です。

## カード

| ファイル | 内容 |
| --- | --- |
| `contributions.svg` | 直近1年のコントリビューション数と、公開・非公開の内訳です。Discussionなど、APIから内訳を確定できない件数がある場合は `unclassified` と表示します。 |
| `languages.svg` | 言語データのある各リポジトリで言語別バイト数を構成比にし、リポジトリを同じ重みで平均します。上位7言語と残りの合計を、1目盛り1%の円形の計器で表示します。 |
| `activity.svg` | 直近18週の日別コントリビューション数です。1列が1週間で、上が日曜日です。 |
| `monthly.svg` | 当月を含む直近12か月の月別コントリビューション数です。月の区切りはUTCで、右端の `NOW` は当月の途中の値です。 |
| `breakdown.svg` | 直近1年のコントリビューション数を、コミット・PR・Issue・レビュー・リポジトリ作成の種類別に表示します。トークンで読めず種類の分からない非公開分は `PRIVATE`、Discussionなど種類別の件数がないものは `OTHER` にまとめます。 |
| `streak.svg` | 現在の連続活動日数と、直近365日の最長の連続日数、活動した日数です。下の帯は直近365日を並べたもので、最長の連続を差し色、現在の連続を赤で示します。現在の連続が直近365日より前から続いている場合は `streak began earlier` と表示し、最長の連続日数には365日に収まらない分も含めます。このため、最長の連続日数が活動した日数を上回ることがあります。取得できる最初の日まで連続が続いている場合は、それより前の日を確認できないため `streak may be longer` と表示します。 |

言語は、対象ユーザーが所有するリポジトリのうち、フォークを除いて集計します。

### 公開されるデータ

公開リポジトリに出力したSVGは誰でも閲覧できます。GitHubが非公開のコントリビューションを返す場合、`contributions.svg` には非公開分の年間件数が表示され、`activity.svg`、`monthly.svg`、`streak.svg` には日別・月別の件数に含まれます。`breakdown.svg` では、種類の分かる非公開分は各種類の件数に含まれ、残りは `PRIVATE` に表示されます。取得できる件数は、[GitHubプロフィールの公開設定](https://docs.github.com/ja/graphql/reference/users#contributionscollection)と、件数の取得に使うトークンの権限に依存します。プロフィールで非公開のコントリビューションを表示していない場合でも、トークンで読める非公開リポジトリの活動は件数に含まれます。Actionが件数の取得に使う標準の `GITHUB_TOKEN` で読めるのはワークフローを実行するリポジトリだけですが、`gh auth token` などで[ローカルで生成](#ローカルでの実行)する場合は、そのトークンで読める非公開リポジトリの活動も含まれます。非公開リポジトリの活動を確実に除くには、`public-only` を指定してください。

対象ユーザーが所有する非公開リポジトリに `token` のトークンでアクセスできる場合、そのリポジトリの言語も `languages.svg` の構成比に含まれます。SVGにはリポジトリ名を含めず、集計値を出力します。公開前に内容を確かめるには、[ローカルで生成](#ローカルでの実行)するか、Actionに `branch: ""` を指定して後続のステップで出力を確認します。

## 使い方

統計はGitHub.comから取得します。

### 1. ワークフローを追加する

[公開のプロフィールリポジトリ](https://docs.github.com/ja/account-and-profile/how-tos/profile-customization/managing-your-profile-readme)（`ユーザー名/ユーザー名`）のデフォルトブランチに `.github/workflows/stats.yml` を追加します。`contents: write` は、標準の `GITHUB_TOKEN` でカード専用ブランチへ書き込むために必要です。

この例は `nobuo-miura/commit-telemetry` の `v1` タグが公開されてから使えます。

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

この例では `monthly`、`activity`、`languages` の更新を毎日18:17（UTC）にスケジュールします。`concurrency` により、定期実行と手動実行が同じブランチへ並行して書き込むのを防ぎます。同じブランチに公開するワークフローが複数ある場合は、`group` を同じ名前にしてください。

### 2. 一度実行する

**Actions** タブで **Update stats cards** を選び、**Run workflow** を押します。成功すると、同じリポジトリの `output` ブランチにカードが出力されます。

### 3. READMEに貼る

次の例の `USERNAME` をすべて自分のユーザー名に置き換えて、プロフィールのREADMEに貼ります。`branch` を変更した場合は、URLの `output` も変更します。

```html
<p>
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/monthly.svg" width="99%" alt="Monthly contributions">
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/activity.svg" width="49%" alt="Activity">
  <img src="https://raw.githubusercontent.com/USERNAME/USERNAME/output/languages.svg" width="49%" alt="Language composition">
</p>
```

公開リポジトリに60日間アクティビティがないと、GitHubは定期実行を無効にします。[Actionsタブから再度有効にできます。](https://docs.github.com/ja/actions/how-tos/manage-workflow-runs/disable-and-enable-workflows)

## 設定

| 入力 | 既定値 | 内容 |
| --- | --- | --- |
| `user` | リポジトリの所有者 | 対象のGitHubユーザー名です。組織所有のリポジトリでは、個人のユーザー名を明示してください。 |
| `cards` | すべて | 出力するカードです。ファイル名から `.svg` を除いた名前を、カンマ区切りで指定します。 |
| `public-only` | なし | 非公開リポジトリの分を除くカードです。`cards` と同じ名前をカンマ区切りで指定します。`all` ですべてのカードが対象になります。 |
| `accent` | 金色 | 差し色です。`"#5cc3d6"` のような色コードで指定します。カードごとにも指定できます。 |
| `token` | `github.token` | 言語の読み取りに使うトークンです。件数の読み取りには、常に標準の `GITHUB_TOKEN` を使います。 |
| `branch` | `output` | カードを公開するブランチです。空にすると、公開せずに生成だけを行います。 |

生成だけを行う場合は `branch: ""` を指定します。この場合、`contents: write` は不要です。Actionのステップに `id: stats` を付けると、同じジョブの後続ステップで `${{ steps.stats.outputs.path }}` から生成先のディレクトリを参照できます。

公開先にはカード専用のブランチを指定してください。前回と同じSVG一式が生成された場合は更新をスキップします。内容やファイルの構成が変わると、選択したカードだけを含む1コミットでブランチの履歴を置き換えます。`cards` の指定から外したファイルは、次の公開時にブランチから消えます。

デフォルトブランチや、先端コミットにこのActionの生成マーカーがない既存ブランチへの公開はエラーになります。`output` を別の用途に使っている場合は、まだ存在しないブランチ名を指定してください。

書き込みに失敗した場合は、ジョブに `contents: write` があり、公開先ブランチの保護設定やルールセットが強制プッシュを許可しているか確認してください。別の実行が先にブランチを更新した場合は、その更新を保護するため今回の公開が失敗することがあります。

### 公開分だけのカードにする

既定では、取得できた非公開の分もカードに含まれます。カードごとに除きたい場合は、`public-only` に指定します。次の例では、`languages` は取得できた分をすべて含め、`monthly` と `activity` は公開リポジトリの分だけにします。

```yaml
        with:
          cards: monthly,activity,languages
          public-only: monthly,activity
```

対象のカードには `public only` と表示されます。`contributions` は公開・非公開の内訳がなくなり、公開分の件数だけになります。Discussionなど、公開かどうかをAPIから確定できない件数は含めません。`breakdown` は公開リポジトリだと確定できた種類別の件数だけになり、`PRIVATE` と `OTHER` は表示しません。

`streak` を公開分だけにすると、直近365日の活動した日をすべて1日ずつ数え直すため、APIの呼び出しが増えます。それより前の日は、現在の連続が続いている日だけを数え直します。数え直す日のうち、1日に100を超えるリポジトリで同じ種類の活動をした日があると、公開分を確定できないためエラーになります。

### 差し色を変える

月別のグラフ、活動の六角形、言語の1位などに使う金色は、`accent` で変えられます。六角形の濃淡は、指定した色から作ります。年間の数字や非公開の枠に使う赤は変わりません。

```yaml
        with:
          accent: "#5cc3d6"
```

カードごとに変える場合は、`カード名=色コード` をカンマ区切りで指定します。次の例では、`monthly` は水色、`activity` は緑になり、指定していない `languages` は金色のままです。

```yaml
          accent: "monthly=#5cc3d6,activity=#6fcf97"
```

カード名のない色コードを1つ加えると、名前を指定していないカードの色になります。次の例では、`monthly` は緑、`activity` と `languages` は水色になります。

```yaml
          accent: "#5cc3d6,monthly=#6fcf97"
```

YAMLでは `#` 以降がコメントになる場合があるため、指定は引用符で囲んでください。`5cc3d6` のように `#` を省いても指定できます。

### 非公開リポジトリの言語を含める

公開プロフィールリポジトリで標準の `GITHUB_TOKEN` を使う場合、言語カードの集計対象は公開リポジトリです。自分が所有する非公開リポジトリの言語も集計する場合は、次のように設定します。

1. [Fine-grained personal access token](https://github.com/settings/personal-access-tokens/new) を作ります。`Resource owner` に自分のアカウントを指定し、集計に含める非公開リポジトリを選びます。所有する非公開リポジトリを一括で対象にする場合は `All repositories` を選べます。リポジトリの権限は `Metadata` の読み取りにします。
2. プロフィールリポジトリのSecretsに `STATS_TOKEN` という名前で登録します。
3. ワークフローの `with` に次の行を加えます。

```yaml
          token: ${{ secrets.STATS_TOKEN }}
```

`token` に指定したトークンは、言語の読み取りだけに使います。Fine-grained personal access tokenでは一部の活動が件数から抜けることがあるため、件数の読み取りとブランチへの公開には、ワークフロー標準の `GITHUB_TOKEN` を使います。

## ローカルでの実行

このリポジトリをクローンし、[go.mod](go.mod) に記載のGoと、ログイン済みの [GitHub CLI](https://cli.github.com/) を用意します。リポジトリのルートで `USERNAME` を対象ユーザー名に置き換えて実行します。

```bash
GITHUB_TOKEN=$(gh auth token) go run . -user USERNAME -cards monthly,activity,languages
```

既定の出力先は `dist/` です。`-out` で変更できます。`-cards` を省くと全カードを生成します。公開分だけにするカードは `-public-only`、差し色は `-accent` で指定します。指定したカードと同名のSVGは上書きされ、ほかのファイルは出力先に残ります。オプションの一覧は `go run . -h` で確認できます。

### 開発時のチェック

変更を加えたら、リポジトリのルートでビルド、テスト、Lintを実行します。`golangci-lint` のバージョンは [CIの設定](.github/workflows/ci.yml) を参照してください。

```bash
go build ./...
go test -race ./...
golangci-lint run
```

カードのデザインを変えた場合は、`docs/` の見本も作り直します。架空のデータを使うため、トークンは不要です。

```bash
go run ./internal/sample
```

## カードの文字を変えるとき

文字は環境によって見た目が変わらないよう、パスに変換しています。明朝体のフォントには使用中の漢字だけを入れているため、新しい漢字を使うとエラーになります。その場合は、元のフォントから必要な文字を含めて作り直してください。

```bash
uvx --from fonttools pyftsubset ShipporiMinchoB1-ExtraBold.ttf --text="使う文字すべて" --layout-features= \
  --output-file=internal/card/fonts/ShipporiMinchoB1-ExtraBold-subset.ttf
```

## クレジット

- [Shippori Mincho B1](https://github.com/fontdasu/ShipporiMincho)（[SIL Open Font License 1.1](internal/card/fonts/OFL-ShipporiMinchoB1.txt)）
- [Geist](https://github.com/vercel/geist-font)（[SIL Open Font License 1.1](internal/card/fonts/OFL-Geist.txt)）

## ライセンス

[MIT](LICENSE.md)。ただし、`internal/card/fonts/` のフォントはSIL Open Font License 1.1です。

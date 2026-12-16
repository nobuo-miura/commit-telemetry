#!/usr/bin/env bash
# CARDS_DIR のカードを、GITHUB_REPOSITORY の CARDS_BRANCH ブランチに1コミットで公開する。
# 履歴を増やさないためブランチごと置き換えるので、このスクリプトが作ったブランチ以外には書き込まない。
set -euo pipefail

marker="Stats-Cards: generated"
remote="${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}.git"
ref="refs/heads/${CARDS_BRANCH}"

fail() {
  echo "::error::$1"
  exit 1
}

# トークンがコマンドライン引数やURLに出ないよう、環境変数でgitに渡す
auth="$(printf 'x-access-token:%s' "$PUSH_TOKEN" | base64 | tr -d '\n')"
echo "::add-mask::$auth"
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0="http.${GITHUB_SERVER_URL}/.extraheader"
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic $auth"
export GIT_TERMINAL_PROMPT=0

git check-ref-format "$ref" || fail "Invalid branch name: ${CARDS_BRANCH}"

cd "$CARDS_DIR"
git init -q -b "$CARDS_BRANCH"
git add -- *.svg

default_ref="$(git ls-remote --symref "$remote" HEAD | awk '$1 == "ref:" && $3 == "HEAD" { print $2 }')"
[ "$ref" != "$default_ref" ] || fail "Refusing to replace the default branch: ${CARDS_BRANCH}"

# ls-remote は末尾が一致する別の参照（同じ名前のタグなど）も返すため、完全に一致するものだけを使う
current="$(git ls-remote "$remote" "$ref" | awk -v ref="$ref" '$2 == ref { print $1 }')"
if [ -n "$current" ]; then
  git fetch -q --depth=1 "$remote" "$ref"
  if ! git log -1 --format=%B FETCH_HEAD | grep -qxF "$marker"; then
    fail "Branch ${CARDS_BRANCH} was not created by this action. Delete it or set another name with the branch input."
  fi
  if [ "$(git write-tree)" = "$(git rev-parse 'FETCH_HEAD^{tree}')" ]; then
    echo "Cards are up to date"
    exit 0
  fi
fi

git -c user.name="github-actions[bot]" \
  -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
  commit -q -m "chore: update stats cards" -m "$marker"
# 確認した後にほかの処理がブランチを更新していた場合は、上書きせずに失敗させる
# 宛先を1つの名前で指定すると、末尾が一致する別の参照に解釈されることがある。
# 「*」を付けた形式では名前がそのまま使われる（手元のブランチは1つだけなので、ほかには何も送られない）
git push -q --force-with-lease="${ref}:${current}" "$remote" "${ref}*:${ref}*" ||
  fail "Could not push to ${CARDS_BRANCH}. Check that the job has 'contents: write' permission."
echo "Published cards to ${CARDS_BRANCH}"

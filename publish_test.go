package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// publishEnv は、ローカルのベアリポジトリをGitHubに見立てて publish.sh を動かす環境。
type publishEnv struct {
	t      *testing.T
	root   string
	remote string
}

func newPublishEnv(t *testing.T) *publishEnv {
	t.Helper()
	for _, cmd := range []string{"bash", "git"} {
		if _, err := exec.LookPath(cmd); err != nil {
			t.Skipf("%s がない", cmd)
		}
	}
	// 実行者のgit設定（コミット署名など）に左右されないようにする
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	e := &publishEnv{t: t, root: root, remote: filepath.Join(root, "octocat/octocat.git")}
	e.git(root, "init", "-q", "--bare", "-b", "main", e.remote)
	e.pushBranch("main", "README.md")
	return e
}

func (e *publishEnv) git(dir string, args ...string) string {
	e.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// pushBranch は、利用者が自分で作ったブランチを用意する。
func (e *publishEnv) pushBranch(branch, file string) {
	e.t.Helper()
	dir := e.t.TempDir()
	e.git(dir, "init", "-q", "-b", branch)
	if err := os.WriteFile(filepath.Join(dir, file), []byte("user"), 0o600); err != nil {
		e.t.Fatal(err)
	}
	e.git(dir, "add", ".")
	e.git(dir, "commit", "-q", "-m", "user commit")
	e.git(dir, "push", "-q", e.remote, branch)
}

// publish は cards（ファイル名と内容）を branch に公開し、出力を返す。
func (e *publishEnv) publish(branch string, cards map[string]string) (string, error) {
	e.t.Helper()
	dir := e.t.TempDir()
	for name, body := range cards {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "publish.sh")
	cmd.Env = append(os.Environ(),
		"GITHUB_SERVER_URL=file://"+e.root, "GITHUB_REPOSITORY=octocat/octocat",
		"CARDS_DIR="+dir, "CARDS_BRANCH="+branch, "PUSH_TOKEN=dummy")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (e *publishEnv) head(branch string) string {
	e.t.Helper()
	return e.git(e.remote, "rev-parse", "refs/heads/"+branch)
}

func TestPublishReplacesOwnBranch(t *testing.T) {
	e := newPublishEnv(t)
	if out, err := e.publish("output", map[string]string{"a.svg": "1", "b.svg": "1"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	first := e.head("output")

	if out, err := e.publish("output", map[string]string{"a.svg": "1", "b.svg": "1"}); err != nil || !strings.Contains(out, "up to date") {
		t.Errorf("内容が同じなのに更新した: %v\n%s", err, out)
	}
	if got := e.head("output"); got != first {
		t.Error("内容が同じなのにコミットが変わった")
	}

	if out, err := e.publish("output", map[string]string{"a.svg": "2"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := e.git(e.remote, "ls-tree", "--name-only", "output"); got != "a.svg" {
		t.Errorf("ファイル = %q, want a.svg だけ", got)
	}
	if got := e.git(e.remote, "rev-list", "--count", "output"); got != "1" {
		t.Errorf("コミット数 = %s, want 1", got)
	}
}

func TestPublishIgnoresSimilarRefs(t *testing.T) {
	e := newPublishEnv(t)
	// refs/tags/refs/heads/output は、末尾が公開先のブランチと一致する
	e.git(e.remote, "update-ref", "refs/tags/refs/heads/output", "refs/heads/main")
	for _, body := range []string{"1", "2"} {
		if out, err := e.publish("output", map[string]string{"a.svg": body}); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		// 名前では曖昧になるため、コミットIDで内容を確かめる
		commit := e.git(e.remote, "for-each-ref", "--format=%(objectname)", "refs/heads/output")
		if got := e.git(e.remote, "cat-file", "-p", commit+":a.svg"); got != body {
			t.Errorf("公開された内容 = %q, want %q", got, body)
		}
	}
	if tag, main := e.git(e.remote, "rev-parse", "refs/tags/refs/heads/output"), e.head("main"); tag != main {
		t.Error("タグが変わった")
	}
}

func TestPublishKeepsOtherBranches(t *testing.T) {
	tests := []struct{ name, branch, want string }{
		{"既定のブランチ", "main", "default branch"},
		{"利用者が作ったブランチ", "output", "not created by this action"},
		{"不正な名前", "bad..name", "Invalid branch name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPublishEnv(t)
			e.pushBranch("output", "snake.svg")
			before := e.git(e.remote, "for-each-ref")
			out, err := e.publish(tt.branch, map[string]string{"a.svg": "1"})
			if err == nil || !strings.Contains(out, tt.want) {
				t.Errorf("err = %v, 出力に %q がない:\n%s", err, tt.want, out)
			}
			if after := e.git(e.remote, "for-each-ref"); after != before {
				t.Errorf("ブランチが変わった:\n%s\n→\n%s", before, after)
			}
		})
	}
}

package main

import (
	"os"
	"strings"
	"testing"
)

func TestSessionSlug(t *testing.T) {
	got := sessionSlug("/home/lemon/git/journalia/journalia")
	if got != "--home-lemon-git-journalia-journalia--" {
		t.Errorf("unexpected slug %q", got)
	}
}

func TestSwapHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	got, err := swapHome(home+"/git/journalia/journalia", "/home/box")
	if err != nil || got != "/home/box/git/journalia/journalia" {
		t.Errorf("swapHome = %q, %v", got, err)
	}
	if _, err := swapHome("/tmp/elsewhere", "/home/box"); err == nil {
		t.Error("expected error outside home")
	}
}

func TestSwapHomeFollowsGitSymlinks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	outside := t.TempDir()
	os.MkdirAll(home+"/git/org", 0o755)
	os.Symlink(outside, home+"/git/org/repo")
	got, err := swapHome(outside+"/sub", "/home/box")
	if err != nil || got != "/home/box/git/org/repo/sub" {
		t.Errorf("swapHome = %q, %v", got, err)
	}
}

func TestSwapHomeFollowsSymlinkedHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(home+"/git/org/repo", 0o755)
	link := t.TempDir() + "/home"
	os.Symlink(home, link)
	got, err := swapHome(link+"/git/org/repo", "/home/box")
	if err != nil || got != "/home/box/git/org/repo" {
		t.Errorf("swapHome = %q, %v", got, err)
	}
}

func TestRewriteSessionCwd(t *testing.T) {
	src := t.TempDir() + "/s.jsonl"
	os.WriteFile(src, []byte(`{"type":"session","version":3,"cwd":"/var/home/lemon/x"}`+"\n"+`{"type":"message"}`+"\n"), 0o600)
	out, err := rewriteSessionCwd(src, "/home/box/x")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(out)
	data, _ := os.ReadFile(out)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"cwd":"/home/box/x"`) || lines[1] != `{"type":"message"}` {
		t.Errorf("unexpected rewrite: %q", data)
	}
	if _, err := rewriteSessionCwd(src+".missing", "/x"); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestRemoteCheckout(t *testing.T) {
	script := remoteCheckout("", "/home/box/git/agency", "feature")
	if strings.Contains(script, "worktree add") {
		t.Error("main checkout must not add a worktree")
	}
	if !strings.Contains(script, "git checkout -q -B 'feature' origin/'feature'") {
		t.Errorf("missing checkout: %s", script)
	}
	script = remoteCheckout("/home/box/git/journalia", "/home/box/git/journalia/.worktrees/x", "lemon/x")
	if !strings.Contains(script, "git worktree add -q '/home/box/git/journalia/.worktrees/x' -B 'lemon/x' origin/'lemon/x'") {
		t.Errorf("missing worktree add: %s", script)
	}
}

func TestUnpublished(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		if _, err := gitIn(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init")
	if !unpublished(dir) {
		t.Error("commit without any remote counts as unpublished")
	}
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	if unpublished(dir) {
		t.Error("clean and on a remote ref is published")
	}
	os.WriteFile(dir+"/f", []byte("x"), 0o600)
	if !unpublished(dir) {
		t.Error("dirty tree is unpublished")
	}
}

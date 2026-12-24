package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// How the hook reads a shell command: each git command it finds, the folder
// it runs in, and whether the reading followed it. Quotes, escapes, subshells,
// heredocs, redirections, cd and pushd, env and git's own options are
// followed; git anywhere else is "unknown" (a write, for the hook).
func TestReadShell(t *testing.T) {
	// every folder exists but those named "missing": a cd elsewhere succeeds
	defer func(f func(string) bool) { isDir = f }(isDir)
	isDir = func(p string) bool { return !strings.Contains(p, "missing") }
	for cmd, want := range map[string]string{ // runs as "dir:subcommand", unknown as "dir:?"
		"git commit -m x":                                                    "/w:commit",
		"git -C inner commit -m x":                                           "/w/inner:commit",
		"git -C a -C b status":                                               "/w/a/b:status",
		"git -C /abs/repo log":                                               "/abs/repo:log",
		"cd sub && git commit":                                               "/w/sub:commit",
		"cd sub; git -C x add . && git log":                                  "/w/sub/x:add /w/sub:log",
		"cd $HOME && git commit":                                             ":commit",
		"(cd sound && git pull) && (cd dmg && git pull)":                     "/w/sound:pull /w/dmg:pull",
		"pushd ../dmg && git commit":                                         "/dmg:commit",
		"pushd a && pushd b && popd && git status":                           "/w/a:status",
		"cd dmg >/dev/null && git commit":                                    "/w/dmg:commit",
		"cd dmg 2>/dev/null || exit 1; git commit":                           "/w/dmg:commit",
		"cd -P dmg && git commit":                                            "/w/dmg:commit",
		"X=$(cd ../dmg && pwd); git commit":                                  "/w:commit",
		"(cd ../dmg && ls); git commit":                                      "/w:commit",
		`cd "Projects (old)/dmg3" && git commit`:                             "/w/Projects (old)/dmg3:commit",
		"cd 'a&b/dmg4' && git commit":                                        "/w/a&b/dmg4:commit",
		`cd with\ space/dmg2 && git commit`:                                  "/w/with space/dmg2:commit",
		"git commit -m 'wip; cd ../dmg && git push'":                         "/w:commit",
		"git commit -F - <<EOF\nmsg\ncd ../dmg && git push\nEOF\ngit status": "/w:commit /w:status",
		"git commit -F - <<-'END'\n\tcd x && git push\n\tEND\n":              "/w:commit",
		"GIT_DIR=../dmg/.git GIT_WORK_TREE=../dmg git commit":                "/dmg:commit",
		"git --git-dir=../dmg/.git commit":                                   "/dmg:commit",
		"git --git-dir ../dmg/.git --work-tree=../dmg commit":                "/dmg:commit",
		"env -C ../dmg git commit":                                           "/dmg:commit",
		"env -i GIT_DIR=/r/.git git log":                                     "/r:log",
		"bash -lc 'cd x && git commit'":                                      "/w/x:commit",
		"if ! git diff --quiet; then git commit -am x; fi":                   "/w:diff /w:commit",
		`for f in a.txt; do git add "$f"; done`:                              "/w:add",
		"! git commit -m x":                                                  "/w:commit",
		"time git push":                                                      "/w:push",
		"timeout 30 git commit":                                              "/w:commit",
		`\git commit`:                                                        "/w:commit",
		"sudo -u bob git status":                                             "/w:status",
		"ls | xargs git add":                                                 "/w:add",
		`echo "(cd ../dmg && git commit)" > notes.txt`:                       "",
		`echo "$(git rev-parse HEAD)"`:                                       "/w:rev-parse",
		"echo $(git rev-parse HEAD)":                                         "/w:rev-parse",
		"echo `git rev-parse HEAD`":                                          "/w:rev-parse",
		"ls && npm test":                                                     "",
		"git":                                                                "/w:--version",
		"git commit -m 'oops":                                                ":?",
		"cd .git/hooks && git status":                                        "/w/.git/hooks:status",
		"gitbrella fix --apply":                                              "",
		"/usr/bin/git -c core.pager=cat push":                                "/w:push",
		"echo git is great":                                                  "",
		"printf '%s\\n' git; which git; command -v git":                      "/w:--version",
		"git -C $(pwd)/dmg commit":                                           "/w/dmg:commit",
		"cd -P lnk/.. && git commit":                                         "/w:commit",
		"export GIT_DIR=../dmg/.git; git commit":                             "/dmg:commit",
		"GIT_DIR=/x/.git; git commit":                                        "/w:commit",
		"(export GIT_DIR=/x/.git); git commit":                               "/w:commit",
		"export GIT_DIR=/x/.git; unset GIT_DIR; git commit":                  "/w:commit",
		"sudo -u bob git -C dmg commit":                                      "/w/dmg:commit",
		"nice git -C dmg commit":                                             "/w/dmg:commit",
		// the last review (K1–K12)
		"cd $(git rev-parse --show-toplevel) && git commit -am x": "/w:rev-parse :commit",
		"git -C $(pwd) commit":                                                       "/w:commit",
		"cd dmg && git commit -am x # do not push yet":                               "/w/dmg:commit",
		"git log -5 # what's new":                                                    "/w:log",
		"# merge a << b\ncd dmg\ngit commit -am x":                                   "/w/dmg:commit",
		"git -C dmg commit -m \"$(cat <<'EOF'\nFix the user's bug (really\nEOF\n)\"": "/w/dmg:commit",
		"rm -f .git/index.lock":                                                      "/w:>git",
		"mv '.git/index 2' .git/index":                                               "/w:>git",
		"echo x > dmg/.git/HEAD":                                                     "/w/dmg:>git",
		"cat .git/HEAD":                                                              "",
		"ls -la .git && grep x .git/config":                                          "",
		"timeout 60 bash -c 'git commit -am x'":                                      "/w:commit",
		"sudo sh -c 'cd dmg && git commit'":                                          "/w/dmg:commit",
		"bash -o pipefail -c 'git push'":                                             "/w:push",
		`eval "git commit -am x"`:                                                    "/w:commit",
		"watch -n1 'git status'":                                                     "/w:status",
		"G=git; $G commit":                                                           "/w:commit",
		"for d in dmg ok; do git -C \"$d\" commit -am x; done":                       "/w/dmg:commit /w/ok:commit",
		"R=/abs/dmg; cd \"$R\" && git commit":                                        "/abs/dmg:commit",
		"ls | xargs -I{} git -C {} commit":                                           ":commit",
		"bash <<'EOF'\ngit commit -am x\nEOF":                                        "/w:commit",
		"bash <<< 'git push'":                                                        "/w:push",
		"cat <<EOF | sh\ngit commit -am x\nEOF":                                      "/w:commit",
		"python3 - <<EOF\nimport os; os.system('git commit')\nEOF":                   "/w:?",
		"cat <(git commit -am x)":                                                    "/w:commit",
		"git --git-dir=../dmg/.git --work-tree=. commit":                             "/dmg:commit /w:commit",
		"git --work-tree=../ok commit":                                               "/w:commit /ok:commit",
		"(cd dmg && case x in x) git commit;; esac)":                                 "/w/dmg:commit",
		"echo $((1<<2)); git commit":                                                 "/w:commit",
		"f(){ git commit; }; cd dmg && f":                                            "/w/dmg:commit",
		"cd ../ok\r\ngit commit":                                                     ":commit /w:commit",
		"builtin cd dmg && git commit":                                               "/w/dmg:commit",
		"command cd dmg && git commit":                                               "/w/dmg:commit",
		// the review of the reader (P1–P12)
		"for d in ok dmg; do (cd \"$d\" && git add -A && git commit -m x); done": "/w/ok:add /w/ok:commit /w/dmg:add /w/dmg:commit",
		"for d in /abs/dmg /abs/ok; do cd $d && git commit -am x; done":          "/abs/dmg:commit /abs/ok:commit",
		"git -C ../ok commit -m \"Fix parse() bug\"":                             "/ok:commit",
		"cd ../ok && git commit -m \"Refactor function names\"":                  "/ok:commit",
		"git -C dmg status && git -C ok commit -m \"fix init()\"":                "/w/dmg:status /w/ok:commit",
		"git commit -F - <<'EOF'\nadd function x() and alias y=z\nEOF":           "/w:commit",
		"cd .git && rm -f index.lock":                                            "/w:>git",
		"cd .git; echo 'ref: refs/heads/main' > HEAD":                            "/w:>git",
		"rm -f \"$(git rev-parse --git-dir)/index.lock\"":                        "/w:rev-parse /w:>git",
		"rm -f \"$(git rev-parse --git-path index.lock)\"":                       "/w:rev-parse /w:>git",
		"G=.git; echo x > $G/HEAD":                                               "/w:>git",
		"find .git -name '*.lock' | xargs rm -f":                                 "/w:>git",
		"perl -pi -e 's/a/b/' .git/config":                                       "/w:>git",
		"python3 -c \"open('.git/HEAD','w').write('x')\"":                        "/w:>git",
		"cat > /tmp/gcd-f.sh <<'X'\ngit commit -am x\nX\nbash /tmp/gcd-f.sh":     "/w:commit",
		"GIT=$(which git); $GIT commit -am x":                                    "/w:commit",
		"G=\"$(command -v git)\"; \"$G\" commit":                                 "/w:--version /w:commit",
		"X=$(foo git); $X commit":                                                "/w:? /w:?",
		"cd /abs/dmg 2>/dev/null || cd /abs/ok; git commit -am x":                "/abs/dmg:commit",
		"cd /abs/missing 2>/dev/null || cd /abs/ok; git commit -am x":            "/abs/missing:commit /abs/ok:commit",
		"test -d x && cd x; git commit":                                          "/w/x:commit /w:commit",
		"if [ -d dmg ]; then cd dmg; else cd ok; fi; git commit":                 "/w/dmg:commit /w/ok:commit",
		"case $1 in a) cd dmg;; b) cd ok;; esac; git commit":                     "/w/dmg:commit /w/ok:commit /w:commit",
		"case $1 in a) cd dmg;; *) cd ok;; esac; git commit":                     "/w/dmg:commit /w/ok:commit",
		"cd missing; git commit":                                                 "/w/missing:commit /w:commit",
		"mkdir new && cd new && git init":                                        "/w/new:init",
		"cd dmg & git commit":                                                    "/w:commit",
		"while read d; do git -C \"$d\" pull; done < list.txt":                   ":pull",
		"cp -R .git /tmp/b":                                                      "",
		"cp backup .git/index":                                                   "/w:>git",
		"tar czf b.tgz .git":                                                     "",
		"tar xzf b.tgz -C .git":                                                  "/w:>git",
		"rsync -a --exclude .git ./ /x/":                                         "",
		"fd --exclude .git":                                                      "",
		"xattr -l .git/index":                                                    "",
		"xattr -d com.apple.x .git/index":                                        "/w:>git",
		"sed -n 1,5p .git/config":                                                "",
		"sed -i '' s/a/b/ .git/config":                                           "/w:>git",
		"awk '{print}' .git/packed-refs":                                         "",
		"sort .git/packed-refs":                                                  "",
		"gh pr checkout 12":                                                      "/w:gh",
		"gh pr view 12":                                                          "",
		"git-lfs install":                                                        "/w:lfs",
		"echo x >& .git/HEAD":                                                    "/w:>git",
		"dd if=/dev/zero of=.git/index count=0":                                  "/w:>git",
		"env -S 'git commit'":                                                    "/w:commit",
		"sudo -D dmg git commit":                                                 "/w/dmg:commit",
		"cat <<EOF\n$(git commit -am x)\nEOF":                                    "/w:commit",
		"cat <<'EOF'\n$(git commit -am x)\nEOF":                                  "",
		"echo $((git commit) )":                                                  "/w:commit",
		"((x=1<<2)); git commit":                                                 "/w:commit",
		"alias g='git -C x'":                                                     "",
		"alias g='git -C x'; g commit -m 'a b'":                                  "/w/x:commit",
		"alias ls='ls -G'; ls .git":                                              "",
		"alias git='git -C x'; git commit":                                       "/w/x:commit",
		"function f { git push; }":                                               "",
		// the review of the parser
		"case a in a) cd dmg;& b) git commit -am x;; esac":                                                   "/w/dmg:commit /w:commit",
		"case a in a) cd dmg;;& b) git commit -am x;; esac":                                                  "/w/dmg:commit /w:commit",
		"f() { cd dmg; }; f; git commit -am x":                                                               "/w/dmg:commit",
		"f() { f; }; f":                                                                                      "/w:?",
		"g() { git -C \"$1\" commit; }; g dmg":                                                               ":commit /w/dmg:commit",
		"echo hi | exit; git -C dmg commit -am x":                                                            "/w/dmg:commit",
		"return; git -C dmg commit -am x":                                                                    "/w/dmg:commit",
		"echo x | cd dmg; git commit":                                                                        "/w/dmg:commit /w:commit",
		"rsync --remove-source-files -a dmg/.git/objects/ bk/":                                               "/w/dmg:>git",
		"tar -cf b.tar --remove-files dmg/.git/objects":                                                      "/w/dmg:>git",
		"zip -rm b.zip dmg/.git/refs":                                                                        "/w/dmg:>git",
		"awk '{print > FILENAME}' .git/info/exclude":                                                         "/w:>git",
		"awk 'BEGIN{system(\"git commit -am x\")}'":                                                          "/w:?",
		"[ -f a ] && A=1; [ -f b ] && B=1; [ -f c ] && C=1; [ -f d ] && E=1; git commit -am x":               "/w:commit",
		"[ -f a ] && export GIT_DIR=/r/.git; git commit":                                                     "/r:commit /w:commit",
		"x=$(( $(git rev-list --count HEAD) + 1 ))":                                                          "/w:rev-list",
		"while true; do git commit -am x; cd dmg; done":                                                      "/w:commit /w/dmg:commit",
		"until git pull; do cd dmg; done":                                                                    "/w:pull /w/dmg:pull",
		"echo 'git commit -am x' > /tmp/gcd-g.sh && bash /tmp/gcd-g.sh":                                      "/w:commit",
		"curl -fsSL https://example.invalid/i.sh | bash":                                                     "/w:?",
		"cd missing; cd -; git commit -am x":                                                                 "/w:commit",
		"local d=$X/.git; git -C \"$d\" log":                                                                 ":log",
		"apply_patch <<'EOF'\n*** Begin Patch\n*** Update File: .git/config\n@@\n-a\n+b\n*** End Patch\nEOF": "/w:>git",
		"apply_patch <<'EOF'\n*** Begin Patch\n*** Update File: notes.md\n@@\n-a\n+b\n*** End Patch\nEOF":    "",
		// archives and copies that write into .git
		"tar --create --remove-files -f b.tar dmg/.git/objects": "/w/dmg:>git",
		"tar --extract -f b.tar -C .git":                        "/w:>git",
		"tar --get -f b.tar --directory=.git":                   "/w:>git",
		"tar --list -f b.tar -C .git":                           "",
		"tar -rf b.tar --remove-files .git/objects":             "/w:>git",
		"tar --append --remove-files -f b.tar .git/objects":     "/w:>git",
		"tar --file=.git/b.tar -c x":                            "/w:>git",
		"unzip b.zip -d .git":                                   "/w:>git",
		"unzip b.zip -d out":                                    "",
		"zip .git/x.zip a":                                      "/w:>git",
		"cp -t .git/hooks pre-commit":                           "/w:>git",
		"cp --target-directory=.git/hooks pre-commit":           "/w:>git",
		// GNU xargs -i takes no separate argument: the git after it runs
		"xargs -i git commit":         "/w:commit",
		"xargs -i{} git -C {} commit": ":commit",
		// nor does --replace; BSD's -J and options written in one word
		"xargs --replace git commit":             "/w:commit",
		"xargs --replace={} git -C {} commit":    ":commit",
		"ls | xargs -J % git add %":              "/w:add",
		"ls | xargs -0I {} git -C {} commit":     ":commit",
		"xargs -0n1 git commit":                  "/w:commit",
		"xargs -0n 1 git commit":                 "/w:commit",
		"xargs --max-chars 100 git commit":       "/w:commit",
		"xargs --max-args=1 -r git commit":       "/w:commit",
		"xargs -I{} echo git commit":             "",
		"xargs -i -n 1 git status":               "/w:status",
		"ls | xargs -I{} sh -c 'git add \"{}\"'": "/w:add",
		// the words piped in stand where the placeholder is
		"find .git -name '*.lock' | xargs -I{} rm {}":            "/w:>git",
		"find .git -name '*.lock' | xargs -I {} rm -f {}":        "/w:>git",
		"find .git -name '* 2' -print0 | xargs -0 -i{} rm -f {}": "/w:>git",
		"find .git -name '* 2' | xargs -i mv {} /tmp/x":          "/w:>git",
		"find .git -name '* 2' | xargs --replace=F rm F":         "/w:>git",
		"find .git -name '* 2' | xargs -J % mv % /tmp/x":         "/w:>git",
		"find .git -name '* 2' | xargs -I{} sh -c 'rm \"{}\"'":   "/w:>git",
		"echo .git/a .git/b | xargs -I{} rm {}":                  "/w:>git",
		"ls dmg | xargs -I{} rm dmg/.git/{}":                     ":>git /w/dmg:>git",
		"find .git -name '* 2' | xargs -J % rm":                  "/w:>git",
		// $1 and $@ of sh -c, functions and loops over them
		"find .git -name '* 2' | xargs sh -c 'rm \"$@\"' _":                           "/w:>git",
		"find .git -name '* 2' | xargs sh -c 'rm \"$@\"'":                             "/w:>git",
		"find .git -name '* 2' | xargs -n1 sh -c 'rm \"$0\"'":                         "/w:>git",
		"find .git -name '* 2' | xargs -I{} sh -c 'rm \"${1}\"' _ {}":                 "/w:>git",
		"find .git -name '* 2' | xargs sh -c 'for f in \"$@\"; do rm \"$f\"; done' _": "/w:>git",
		"find .git -name '* 2' | xargs sh -c 'for f; do rm \"$f\"; done' _":           "/w:>git",
		"bash -lc 'find .git | xargs -I{} sh -c \"rm \\\"\\$1\\\"\" _ {}'":            "/w:>git",
		"sh -c 'rm \"$1\"' _ .git/index.lock":                                         "/w:>git",
		"sh -c 'rm \"$1\"' _ notes.txt":                                               "",
		"sh -c 'cat \"$1\"' _ .git/HEAD":                                              "",
		"sh -c '\"$@\"' _ git commit":                                                 "/w:commit",
		"f() { rm \"$1\"; }; f .git/index.lock":                                       "/w:>git",
		"f() { git \"$@\"; }; f status; f commit -m x":                                "/w:$@ /w:$@ /w:commit",
		"f() { git -C \"$1\" commit; shift; }; f ok dmg":                              ":commit",
		"sh -c 'while [ $# -gt 0 ]; do git -C \"$1\" commit; shift; done' _ ok dmg":   ":commit",
		// a filter between, a read, a substitution, a glob
		"find .git -name '* 2' | grep lock | xargs rm":                       "/w:>git",
		"find .git -name '* 2' | sort | head -5 | xargs -I{} rm {}":          "/w:>git",
		"find .git -name '* 2' | wc -l | xargs touch":                        "",
		"find .git -name '* 2' | while read -r f; do rm \"$f\"; done":        "/w:>git",
		"find .git -print0 | while IFS= read -r -d '' f; do rm \"$f\"; done": "/w:>git",
		"find .git -name '* 2' | sh -c 'while read f; do rm \"$f\"; done'":   "/w:>git",
		"find . -name '*.log' | while read -r f; do rm \"$f\"; done":         "",
		"ls | while read d; do git -C \"$d\" commit; done":                   ":commit",
		"rm -f $(find .git -name '* 2' | head -3)":                           "/w:>git",
		"rm -f $(ls .git/*.lock 2>/dev/null)":                                "/w:>git",
		"sleep $(find .git -type f | wc -l)":                                 "",
		"for f in $(find .git -name '* 2'); do rm \"$f\"; done":              "/w:>git",
		"for f in .git/*.lock; do rm \"$f\"; done":                           "/w:>git",
		"for f in .git/*.lock; do cat \"$f\"; done":                          "",
		// a git command piped in
		"echo git commit -m x | xargs -0I {} sh -c '{}'":     "/w:commit",
		"printf 'cd dmg\ngit commit' | xargs -0I{} sh -c {}": "/w/dmg:commit",
		"echo git | xargs -I{} {} commit -m x":               "/w:commit",
		"echo git commit | xargs -I{} echo {}":               "",
		"find .git -name '* 2' | xargs -I{} cat {}":          "",
		"find . -name '*.log' | xargs -I{} rm {}":            "",
		"ls | xargs -I{} mv {} old/{}":                       "",
		"stdbuf -i 0 git -C dmg commit":                      "/w/dmg:commit",
		"git --work-tree ../ok commit":                       "/w:commit /ok:commit",
		// keywords out of place, arithmetic for: read on
		"then git commit":                          "/w:commit",
		"done; git -C dmg commit":                  "/w/dmg:commit",
		"for ((i=0;i<3;i++)); do git commit; done": "/w:commit",
		// too long to read: a git in it is an unknown run
		"git commit " + strings.Repeat("x", 70000): ":?",
		"echo " + strings.Repeat("x", 70000):       "",
	} {
		var got []string
		for _, r := range readShell(cmd, "/w") {
			sub := "?"
			switch {
			case r.IntoGit:
				sub = ">git"
			case !r.Unknown:
				sub = r.Args[0]
			}
			got = append(got, r.Dir+":"+sub)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q:\n got %q\nwant %q", cmd, s, want)
		}
	}
}

// What the second reading guesses only adds: a folder or a subcommand the
// first cannot tell stays so.
func TestReadShellGuessesOnlyAdd(t *testing.T) {
	for _, cmd := range []string{
		"find .. -maxdepth 1 -type d | xargs -n1 sh -c 'cd \"$1\" && git pull' _",
		"find .. -maxdepth 1 -type d | xargs sh -c 'for d in \"$@\"; do git -C \"$d\" commit -m x; done' _",
		"ls .. | xargs -n1 sh -c 'cd \"../$1\" && git commit -m x' _",
		"echo ../ok ../dmg | xargs -n1 sh -c 'git -C \"$0\" commit -m x'",
		"dirs='../ok .'; f() { for r in \"$@\"; do git -C \"$r\" commit -m x; done; }; f $dirs",
		"printf '%s\n' ../ok/.git ../dmg/.git | while read g; do git -C \"$g/..\" commit -m x; done",
		"for g in $(ls -d ../ok/.git .git); do git --git-dir=$g commit -m x; done",
		"sh -c \"git -C \\\"$1\\\" commit -m x\" _ ../ok",
		"f() { set -e -- .; git -C \"$1\" commit; }; f ../ok",
	} {
		if !slices.ContainsFunc(readShell(cmd, "/w"), func(r gitRun) bool { return r.Dir == "" && writes(r) }) {
			t.Errorf("%q: no write in a folder the reading cannot tell", cmd)
		}
	}
	two := readShell("printf 'git -C ok commit\ngit -C dmg commit\n' | xargs -0I{} sh -c {}", "/w")
	if !slices.ContainsFunc(two, func(r gitRun) bool { return r.Dir == "/w/dmg" }) {
		t.Errorf("two commands piped in: %v", two)
	}
}

// A long list piped into xargs does not end the reading before what follows.
func TestReadShellGoesOnAfterALongList(t *testing.T) {
	cmd := "cat <<'EOF' | xargs -I{} touch {}\n" + strings.Repeat("src/file.txt\n", 1800) + "EOF\nrm -f .git/index.lock"
	if !slices.ContainsFunc(readOnce(cmd, "/w"), func(r gitRun) bool { return r.Dir == "/w" && r.IntoGit }) {
		t.Error("the write after the list is not read")
	}
}

// A shell script run by its name or given to a shell is read too (when it is
// a small regular file); a script in another language that mentions git is
// an unknown run.
func TestReadShellReadsScripts(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "deploy.sh"), []byte("#!/bin/sh\nset -e\ncd sub && git commit -am release\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "tool.py"), []byte("#!/usr/bin/env python3\nimport subprocess\nsubprocess.run(['git', 'push'])\n"), 0o755)
	for cmd, want := range map[string]string{
		"bash deploy.sh": filepath.Join(dir, "sub") + ":commit",
		"./deploy.sh":    filepath.Join(dir, "sub") + ":commit",
		"sh ./deploy.sh": filepath.Join(dir, "sub") + ":commit",
		"./tool.py":      dir + ":?",
		"./missing.sh":   "",
	} {
		var got []string
		for _, r := range readShell(cmd, dir) {
			sub := "?"
			if !r.Unknown {
				sub = r.Args[0]
			}
			got = append(got, r.Dir+":"+sub)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: %q, want %q", cmd, s, want)
		}
	}
}

// A script read from a pipe, from stdin, by source or through a symlink is
// read too; one a shell is given but the reading cannot read is an unknown
// run where it runs. A script that runs itself is read once.
func TestReadShellFollowsScriptsEverywhere(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "fix.sh"), []byte("cd sub && git commit -am x\n"), 0o644)
	os.Symlink(filepath.Join(dir, "fix.sh"), filepath.Join(dir, "link.sh"))
	os.WriteFile(filepath.Join(dir, "run.sh"), []byte("#!/bin/sh\ncase \"$1\" in\nall) ./run.sh build && ./run.sh lint ;;\nbuild) git commit -am x ;;\nesac\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "big.sh"), []byte(strings.Repeat("# filler\n", 8<<10)+"git commit -am x\n"), 0o644)
	sub := filepath.Join(dir, "sub") + ":commit"
	for cmd, want := range map[string]string{
		"cat fix.sh | bash":   sub,
		"bash < fix.sh":       sub,
		"source fix.sh":       sub,
		". ./fix.sh":          sub,
		"bash link.sh":        sub,
		"bash missing.sh":     "",
		"source missing.sh":   "",
		"cat missing.sh | sh": "",
		"bash big.sh":         dir + ":?",
		"cat big.sh | sh":     dir + ":?",
		"./run.sh all":        dir + ":? " + dir + ":commit",
	} {
		start := time.Now()
		var got []string
		for _, r := range readShell(cmd, dir) {
			s := "?"
			if !r.Unknown {
				s = r.Args[0]
			}
			got = append(got, r.Dir+":"+s)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: %q, want %q", cmd, s, want)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%q took %s", cmd, d)
		}
	}
}

// rm -r and find -delete on a folder holding a .git write inside it.
func TestReadShellFindsWritesUnderAGitDir(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "repo", ".git"), 0o755)
	os.MkdirAll(filepath.Join(dir, "plain"), 0o755)
	repo := filepath.Join(dir, "repo")
	for cmd, want := range map[string]string{
		"cd repo && find . -name '* 2' -delete":      repo + ":>git",
		"find repo -name '* 2' -exec rm {} \\;":      repo + ":>git",
		"find repo -name '* 2' -exec grep -l x {} +": "",
		"rm -rf repo":       repo + ":>git",
		"rm -rf plain":      "",
		"rm repo/notes.txt": "",
		"cd repo && find . -name node_modules -type d | xargs rm -rf": "",
		"cd repo && find .git -name '*.lock' | xargs rm -f":           repo + ":>git",
	} {
		var got []string
		for _, r := range readShell(cmd, dir) {
			s := "?"
			switch {
			case r.IntoGit:
				s = ">git"
			case !r.Unknown:
				s = r.Args[0]
			}
			got = append(got, r.Dir+":"+s)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: %q, want %q", cmd, s, want)
		}
	}
}

// A reading that would go on too long stops, quickly, with an unknown run.
func TestReadShellStopsInTime(t *testing.T) {
	var vals []string
	for i := 0; i < 60; i++ {
		vals = append(vals, strconv.Itoa(i))
	}
	v := strings.Join(vals, " ")
	cmd := "for a in " + v + "; do for b in " + v + "; do for c in " + v + "; do git -C $a/$b/$c status; done; done; done"
	start := time.Now()
	runs := readShell(cmd, "/w")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %s", d)
	}
	// loops around nothing but compound commands count too
	empty := "for a in " + v + "; do for b in " + v + "; do for c in " + v + "; do for d in " + v + "; do ( : ); done; done; done; done"
	start = time.Now()
	readShell(empty, "/w")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("loops around ( : ) took %s", d)
	}
	if len(runs) == 0 || !runs[len(runs)-1].Unknown || runs[len(runs)-1].Dir != "" {
		t.Fatalf("no unknown run at the end: %d runs", len(runs))
	}
	// and xargs in xargs, each reading its command twice
	nested := "echo a b | " + strings.Repeat("xargs -I{} ", 200) + "git add {}"
	start = time.Now()
	runs = readShell(nested, "/w")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("nested xargs took %s", d)
	}
	if len(runs) == 0 {
		t.Fatal("nested xargs: no run")
	}
	// functions that each pass their arguments on four times over
	chain := ""
	for i := 0; i < 16; i++ {
		chain += fmt.Sprintf("f%d() { f%d \"$@\" \"$@\" \"$@\" \"$@\"; }; ", i, i+1)
	}
	start = time.Now()
	readShell(chain+"f0 a b", "/w")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("growing arguments took %s", d)
	}
	long := "echo " + strings.Repeat("a ", 9000) + "| xargs -I{} rm " + strings.Repeat("{}", 9000)
	start = time.Now()
	readShell(long, "/w")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("many placeholders took %s", d)
	}
}

// git -C takes ~ as the home folder, then follows .. from there.
func TestPhysicalHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	real, _ := filepath.EvalSymlinks(home)
	if got, want := physical("/elsewhere", "~/../x"), filepath.Join(filepath.Dir(real), "x"); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// The reading never panics and never takes long, whatever the command.
func FuzzReadShell(f *testing.F) {
	for _, s := range []string{"git commit -m x", "cd a && git -C b commit", "git commit -m \"$(cat <<'EOF'\nx\nEOF\n)\"",
		"for d in a b; do (cd $d && git push); done", "case x in a) git x;; esac", "echo `a \\`b\\``", "bash -c 'eval \"git x\"'",
		"x=$(( 1 << 2 )); cat <<-E\n\tE\n", "echo $(echo $(echo $(git x)))", "a <(b) >(c) 2>&1 &>> .git/x",
		"if a; then cd b; elif c; then cd d; else cd e; fi; git x", "f(){ git x; }; while f; do cd ..; done", "((x=1<<2)) || cd a"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		start := time.Now()
		readShell(s, "/w")
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("slow: %v for %d bytes", d, len(s))
		}
	})
}

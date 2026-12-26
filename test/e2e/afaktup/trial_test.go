// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The trial of tbhb-dev/afakt#580. It isn't part of the real change. It runs only
// with TRIAL_DIR: on macOS as LaunchAgents, elsewhere with a loop for a schedule.

package afaktup_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var reportLock sync.Mutex

type trial struct {
	*world

	dir, name string
	letters   map[string]string
	stopJob   func()
}

func (t *trial) say(format string, values ...any) {
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().UTC().Format("15:04:05.0"), t.name,
		fmt.Sprintf(format, values...))

	reportLock.Lock()
	defer reportLock.Unlock()

	file, err := os.OpenFile(filepath.Join(t.dir, "results.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = file.WriteString(line)
		_ = file.Close()
	}

	t.Log(line)
}

func (t *trial) release(letter string, faults ...string) string {
	version := t.publish(faults...)
	t.letters[version] = letter
	t.say("published %s %v", letter, faults)

	return version
}

// where says what the three links lead to.
func (t *trial) where() string {
	of := func(link string) string {
		version := t.linked(link)
		if version == "" {
			return "-"
		}

		return t.letters[version]
	}

	return fmt.Sprintf("current=%s updater=%s scheduled=%s",
		of("current"), of("updater"), of("scheduled"))
}

func (t *trial) eventually(limit time.Duration, done func() bool) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if done() {
			return true
		}
	}

	return done()
}

// arrives waits until both links lead to version, and says how long that took and
// which runs happened.
func (t *trial) arrives(version string, since time.Time, limit time.Duration) bool {
	ok := t.eventually(limit, func() bool {
		return t.linked("current") == version && t.linked("updater") == version
	})
	took := time.Since(since)

	time.Sleep(3 * time.Second) // Until the run has ended.
	t.say("both links at %s: %t after %.1f s; %s; runs: %s", t.letters[version], ok,
		took.Seconds(), t.where(), t.runs(since))

	return ok
}

type run struct {
	pid, ppid            int
	version, fault, args string
	exit, killed         string
	start                int64
}

func (t *trial) trace(since time.Time) []*run {
	data, _ := os.ReadFile(filepath.Join(t.folder, "trace"))

	var found []*run

	byPid := map[int]*run{}

	for _, line := range strings.Split(string(data), "\n") {
		fields := map[string]string{}

		for _, field := range strings.Fields(line) {
			key, value, _ := strings.Cut(field, "=")
			fields[key] = value
		}

		pid, _ := strconv.Atoi(fields["pid"])
		at, _ := strconv.ParseInt(fields["t"], 10, 64)

		switch {
		case fields["v"] != "":
			ppid, _ := strconv.Atoi(fields["ppid"])
			one := &run{
				pid: pid, ppid: ppid, version: fields["v"], fault: fields["fault"],
				args: fields["args"], start: at,
			}
			byPid[pid] = one

			if at >= since.UnixMilli() {
				found = append(found, one)
			}
		case byPid[pid] != nil && fields["exit"] != "":
			byPid[pid].exit = fields["exit"]
		case byPid[pid] != nil && fields["kills"] != "":
			byPid[pid].killed = fields["kills"]
		}
	}

	return found
}

// runs lists the update runs, and those that did nothing but their exit.
func (t *trial) runs(since time.Time) string {
	var list []string

	for _, one := range t.trace(since) {
		if one.args != "update" {
			continue
		}

		by := t.letters[one.version]
		if by == "" {
			by = one.version
		}

		if one.ppid > 1 && slices.ContainsFunc(t.trace(since), func(other *run) bool {
			return other.pid == one.ppid
		}) {
			by += "(child)"
		}

		switch {
		case one.exit != "":
			by += " exit " + one.exit
		case one.fault == "update-fails":
			by += " exit 1 (fault)"
		case one.fault == "update-idle":
			by += " exit 0 (fault, idle)"
		default:
			by += " no exit seen"
		}

		list = append(list, by)
	}

	// Quiet runs repeat.
	short := slices.Compact(list)

	return fmt.Sprintf("%d: %s", len(list), strings.Join(short, ", "))
}

func (t *trial) logged() string {
	data, _ := os.ReadFile(filepath.Join(t.dir, "logs", t.name+".log"))

	var lines []string

	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "updates by itself after") {
			lines = append(lines, line)
		}
	}

	return fmt.Sprintf("%d hand-over lines: %s", len(lines), strings.Join(slices.Compact(lines), " | "))
}

func (t *trial) label() string { return "dev.afakt.trial-" + t.name }

func domain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

// start schedules <root>/<link>/afaktup update.
func (t *trial) start(link string) {
	program := filepath.Join(t.root, link, "afaktup")
	log := filepath.Join(t.dir, "logs", t.name+".log")

	if runtime.GOOS != "darwin" {
		t.loop(program, log)

		return
	}

	const script = `ulimit -u $(($(ps -U "$USER" | wc -l) + 60)); exec "$0" update`

	plist := filepath.Join(t.dir, t.name+".plist")
	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key> <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/bash</string>
    <string>-c</string>
    <string>%s</string>
    <string>%s</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HOME</key> <string>%s</string>
    <key>STANDIN_FOLDER</key> <string>%s</string>
    <key>STANDIN_LIST</key> <string>%s</string>
  </dict>
  <key>RunAtLoad</key> <true/>
  <key>StartInterval</key> <integer>60</integer>
  <key>ProcessType</key> <string>Background</string>
  <key>LimitLoadToSessionType</key> <string>Aqua</string>
  <key>StandardOutPath</key> <string>%s</string>
  <key>StandardErrorPath</key> <string>%s</string>
</dict>
</plist>
`, t.label(), script, program, t.home, t.folder, t.site.List, log, log)

	// The wrapper boots out every label in this file, whatever ends the test.
	labels, err := os.OpenFile(filepath.Join(t.dir, "labels"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = fmt.Fprintln(labels, t.label())
		err = errors.Join(err, labels.Close())
	}

	err = errors.Join(err, os.WriteFile(plist, []byte(content), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("/bin/launchctl", "bootstrap", domain(), plist).CombinedOutput()
	if err != nil {
		t.Fatalf("bootstrap: %v, %s", err, out)
	}

	t.stopJob = func() {
		_ = exec.Command("/bin/launchctl", "bootout", domain()+"/"+t.label()).Run()
	}
	t.Cleanup(t.stop)
}

// loop is the schedule without launchd: one run at a time, every two seconds.
func (t *trial) loop(program, log string) {
	const script = `ulimit -u $(($(ps -U "$(id -un)" -L --no-headers | wc -l) + 500)); exec "$0" update`

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		for ctx.Err() == nil {
			out, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return
			}

			command := exec.CommandContext(ctx, "/bin/bash", "-c", script, program)
			command.Env, command.Stdout, command.Stderr = t.env, out, out
			// As launchd ends a job: it asks first, and kills after 20 seconds.
			command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
			command.WaitDelay = 20 * time.Second
			_ = command.Run()
			_ = out.Close()

			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()

	t.stopJob = func() { cancel(); <-done }
	t.Cleanup(t.stop)
}

func (t *trial) stop() {
	if t.stopJob != nil {
		t.stopJob()
		t.stopJob = nil
	}
}

func alive(pid int) bool { return pid > 1 && syscall.Kill(pid, 0) == nil }

// sweep ends what a case left running: only processes from its own trace whose
// command still names its own home folder.
func (t *trial) sweep() {
	for _, one := range t.trace(time.UnixMilli(0)) {
		out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(one.pid)).Output()
		if err == nil && alive(one.pid) && strings.Contains(string(out), t.home) {
			t.say("ending a left process %d: %s", one.pid, strings.TrimSpace(string(out)))
			_ = syscall.Kill(one.pid, syscall.SIGKILL)
		}
	}
}

func newTrial(t *testing.T, dir, name string) *trial {
	here := &trial{world: newWorld(t), dir: dir, name: name, letters: map[string]string{}}
	t.Cleanup(here.sweep)

	return here
}

// install installs A, and points the schedule at it.
func (t *trial) install() string {
	a := t.release("A")
	t.run(t.first(), 0, a)

	err := os.Symlink(filepath.Join(t.root, "versions", a), filepath.Join(t.root, "scheduled"))
	if err != nil {
		t.Fatal(err)
	}

	return a
}

const slow = 6 * time.Minute

func (t *trial) faulty(fault, link string) {
	t.install()
	t.start(link)

	since := time.Now()
	b := t.release("B", fault)
	t.arrives(b, since, slow)

	since = time.Now()
	c := t.release("C")

	if link == "updater" {
		time.Sleep(3 * t.interval())
		t.say("after three intervals: %s; runs: %s", t.where(), t.runs(since))

		return
	}

	t.arrives(c, since, slow)

	since = time.Now()
	d := t.release("D")
	t.arrives(d, since, slow)
	t.eventually(time.Minute, func() bool { return t.linked("scheduled") == c })
	t.say("at the end: %s; %s", t.where(), t.logged())
}

func (t *trial) interval() time.Duration {
	if runtime.GOOS == "darwin" {
		return time.Minute
	}

	return 2 * time.Second
}

func (t *trial) brokenAfakt() {
	t.install()
	t.start("scheduled")

	since := time.Now()
	b := t.release("B", "afakt broken")
	t.eventually(slow, func() bool { return t.linked("updater") == b })
	time.Sleep(2*t.interval() + 3*time.Second)
	t.say("after B: %s; runs: %s", t.where(), t.runs(since))

	since = time.Now()
	c := t.release("C")
	t.arrives(c, since, slow)

	since = time.Now()
	d := t.release("D")
	t.arrives(d, since, slow)
	t.say("at the end: %s; %s", t.where(), t.logged())
}

// goBack goes back by hand from C, with an afaktup in updater that can't start.
func (t *trial) goBack() {
	t.install()
	t.start("scheduled")

	since := time.Now()
	b := t.release("B")
	t.arrives(b, since, slow)

	since = time.Now()
	c := t.release("C")
	t.arrives(c, since, slow)
	t.eventually(time.Minute, func() bool { return t.linked("scheduled") == b })
	t.stop() // In place of "service disable updater", which would reach another job.
	t.say("job stopped; %s", t.where())

	broken := filepath.Join(t.root, "versions", c, "afaktup")

	err := os.WriteFile(broken+".new", make([]byte, 4096), 0o700)
	if err == nil {
		err = os.Rename(broken+".new", broken)
	}

	if err != nil {
		t.Fatal(err)
	}

	shell := func(script string) {
		command := exec.Command("/bin/bash", "-c",
			`ulimit -u $(($(ps -U "$(id -un)"`+threads()+` | wc -l) + `+margin()+`)); exec /bin/bash -c "$0"`, script)
		command.Env = t.env

		out, err := command.CombinedOutput()
		text := strings.TrimSpace(string(out))

		for version, letter := range t.letters {
			text = strings.ReplaceAll(text, version, "<"+letter+">")
		}

		text = strings.ReplaceAll(text, t.home, "$HOME")
		t.say("$ %s -> %v: %s", script, err, text)
	}

	shell(`"$HOME/.local/bin/afaktup" --version`)
	cd := "cd " + strconv.Quote(t.root) + " && "
	shell(cd + `ln -sfn "$(readlink scheduled)" current && ln -sfn "$(readlink scheduled)" updater && ` +
		`"$HOME/.local/bin/afakt" --version && "$HOME/.local/bin/afaktup" --version`)
	shell(cd + `ls -l current updater scheduled | awk '{print $(NF-2), $(NF-1), $NF}' | sed 's|/.*/versions/|versions/|'; ls`)
	t.say("after going back: %s", t.where())
	// What the page warns about: an update brings the bad release back.
	shell(cd + `./scheduled/afaktup update`)
	t.say("after an update by hand: %s", t.where())
}

func threads() string {
	if runtime.GOOS == "darwin" {
		return ""
	}

	return " -L --no-headers"
}

// margin is how many more processes a started program may add.
func margin() string {
	if runtime.GOOS == "darwin" {
		return "60"
	}

	return "500"
}

// between ends the job's process after the hand-over and before scheduled moves.
func (t *trial) between() {
	t.install()
	t.start("scheduled")

	since := time.Now()
	b := t.release("B", "afaktup update-kills-parent")
	t.arrives(b, since, slow)

	since = time.Now()
	c := t.release("C")
	t.arrives(c, since, slow)

	for _, one := range t.trace(since) {
		if one.killed != "" {
			t.say("child %d killed the run %s before it moved scheduled", one.pid, one.killed)
		}
	}

	since = time.Now()

	time.Sleep(2*t.interval() + 3*time.Second)
	t.say("next runs: %s; runs: %s", t.where(), t.runs(since))

	since = time.Now()
	d := t.release("D")
	t.arrives(d, since, slow)
	t.say("at the end: %s; %s", t.where(), t.logged())
}

// during publishes D while B downloads C.
func (t *trial) during() {
	var armed bool

	var lock sync.Mutex

	held, goOn := make(chan struct{}), make(chan struct{})

	t.onBundle(func(http.ResponseWriter, *http.Request, []byte) bool {
		lock.Lock()
		now := armed
		armed = false
		lock.Unlock()

		if now {
			held <- struct{}{}
			<-goOn
		}

		return false
	})
	t.install()
	t.start("scheduled")

	since := time.Now()
	b := t.release("B")
	t.arrives(b, since, slow)

	lock.Lock()
	armed = true
	lock.Unlock()

	since = time.Now()
	t.release("C")

	select {
	case <-held:
	case <-time.After(slow):
		t.Fatal("nobody downloaded C")
	}

	d := t.release("D")
	close(goOn)
	t.arrives(d, since, slow)
	t.say("after C and D: %s; %s", t.where(), t.logged())

	since = time.Now()
	e := t.release("E")
	t.arrives(e, since, slow)
	t.eventually(time.Minute, func() bool { return t.linked("scheduled") == d })
	t.say("at the end: %s", t.where())
}

// hanging publishes a B that ignores SIGTERM, and waits until it hangs as a child.
func (t *trial) hanging() (child, parent int) {
	t.install()
	t.start("scheduled")

	since := time.Now()
	b := t.release("B", "afaktup update-deaf")
	t.arrives(b, since, slow)

	since = time.Now()
	t.release("C")
	t.eventually(slow, func() bool {
		for _, one := range t.trace(since) {
			if one.args == "update" && one.version == b {
				child, parent = one.pid, one.ppid

				return true
			}
		}

		return false
	})
	time.Sleep(3 * time.Second)

	return child, parent
}

func (t *trial) bootOut() {
	child, parent := t.hanging()
	t.say("B hangs as child %d of %d; alive %t %t", child, parent, alive(child), alive(parent))

	since := time.Now()
	t.stop() // bootout: launchd sends SIGTERM to the job's process.

	var parentGone, childGone time.Duration

	t.eventually(time.Minute, func() bool {
		if parentGone == 0 && !alive(parent) {
			parentGone = time.Since(since)
		}

		if childGone == 0 && !alive(child) {
			childGone = time.Since(since)
		}

		return parentGone > 0 && childGone > 0
	})
	t.say("after bootout: parent gone after %.1f s, child after %.1f s (0 means never)",
		parentGone.Seconds(), childGone.Seconds())
	t.say("after bootout: child alive %t, parent alive %t, after %.1f s; %s",
		alive(child), alive(parent), time.Since(since).Seconds(), t.where())
}

func (t *trial) orphan() {
	child, parent := t.hanging()
	t.say("B hangs as child %d of %d; alive %t %t", child, parent, alive(child), alive(parent))

	if !alive(parent) || parent <= 1 {
		t.Fatal("no parent to end")
	}

	since := time.Now()
	_ = syscall.Kill(parent, syscall.SIGKILL)

	for _, wait := range []time.Duration{15 * time.Second, 75 * time.Second} {
		time.Sleep(wait)
		t.say("%.0f s after SIGKILL of the job's process: child alive %t; %s; runs since: %s",
			time.Since(since).Seconds(), alive(child), t.where(), t.runs(since))
	}

	t.stop()
}

func TestTrial580(t *testing.T) {
	dir := os.Getenv("TRIAL_DIR")
	if dir == "" {
		t.Skip("only the trial runs this")
	}

	err := os.MkdirAll(filepath.Join(dir, "logs"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		play func(*trial)
	}{
		{"stuck-fails", func(h *trial) { h.faulty("afaktup update-fails", "updater") }},
		{"stuck-hangs", func(h *trial) { h.faulty("afaktup update-hangs", "updater") }},
		{"stuck-idle", func(h *trial) { h.faulty("afaktup update-idle", "updater") }},
		{"fails", func(h *trial) { h.faulty("afaktup update-fails", "scheduled") }},
		{"hangs", func(h *trial) { h.faulty("afaktup update-hangs", "scheduled") }},
		{"idle", func(h *trial) { h.faulty("afaktup update-idle", "scheduled") }},
		{"deaf", func(h *trial) { h.faulty("afaktup update-deaf", "scheduled") }},
		{"afakt", (*trial).brokenAfakt},
		{"back", (*trial).goBack},
		{"between", (*trial).between},
		{"during", (*trial).during},
		{"bootout", (*trial).bootOut},
		{"orphan", (*trial).orphan},
	}

	wanted := strings.Split(os.Getenv("TRIAL_CASES"), ",")

	for _, one := range cases {
		if !slices.Contains(wanted, one.name) {
			continue
		}

		t.Run(one.name, func(t *testing.T) {
			// First the proof that the job on updater gets stuck, then the rest at once.
			if !strings.HasPrefix(one.name, "stuck-") {
				t.Parallel()
			}

			one.play(newTrial(t, dir, one.name))
		})
	}
}

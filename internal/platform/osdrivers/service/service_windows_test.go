// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

var mark = flag.String("mark", "", "a file that the task of TestSchtasks adds a line to")

// TestMain also is the program that the task of TestSchtasks runs.
func TestMain(m *testing.M) {
	flag.Parse()

	if *mark == "" {
		os.Exit(m.Run())
	}

	file, err := os.OpenFile(*mark, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = file.WriteString("ran\n")
		err = errors.Join(err, file.Close())
	}

	if err != nil {
		os.Exit(1)
	}

	os.Exit(0)
}

func TestNew(t *testing.T) {
	t.Parallel()

	driver := service.New()
	if driver.Run == nil || driver.Prefix != `\afakt\` {
		t.Errorf("got the prefix %q", driver.Prefix)
	}

	_, err := driver.Process(t.Context(), "it")
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("control of a process: %v", err)
	}
}

// scheduler stands in for schtasks.exe, with room for one task.
type scheduler struct {
	name     string   // The task's full name.
	task     string   // Its definition, or nothing without a task.
	fail     int      // The call that fails: the next one at 1.
	changes  []string // The commands that did something to the task.
	runs     bool     // Someone started the task's last definition.
	programs []string
}

var errScheduler = errors.New("schtasks failed")

func (s *scheduler) run(_ context.Context, program string, args ...string) (string, error) {
	s.programs = append(s.programs, program)

	s.fail--
	if s.fail == 0 {
		return "", errScheduler
	}

	if len(args) < 3 {
		return "", errScheduler
	}

	switch {
	case slices.Equal(args, []string{"/Query", "/FO", "CSV", "/NH"}):
		list := `"\Microsoft\Windows\Other","N/A","Ready"` + "\r\n"
		if s.task != "" {
			list += `"` + s.name + `","N/A","Ready"` + "\r\n"
		}

		return list, nil
	case !strings.EqualFold(args[2], s.name) || (s.task == "" && args[0] != "/Create"):
		return "", errScheduler
	case args[0] == "/Query":
		return s.task, nil
	}

	s.changes = append(s.changes, args[0])

	switch args[0] {
	case "/Create":
		content, err := os.ReadFile(args[4])
		if err != nil || len(content) < 2 || content[0] != 0xff || content[1] != 0xfe {
			return "", errors.Join(errScheduler, err)
		}

		units := make([]uint16, (len(content)-2)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(content[2+2*i:])
		}

		s.task, s.runs = string(utf16.Decode(units)), false
	case "/Delete":
		s.task, s.runs = "", false
	case "/Run":
		s.runs = true
	case "/End":
		s.runs = false
	}

	return "", nil
}

func fake(name string) (service.TaskScheduler, *scheduler) {
	system := &scheduler{name: `\afakt\` + name}
	driver := service.New()
	driver.Run = system.run

	return driver, system
}

func every(command ...string) service.Job {
	return service.Job{Name: "it", Command: command, Every: 5 * time.Minute}
}

func TestForeignTaskStays(t *testing.T) {
	t.Parallel()

	for name, theirs := range map[string]struct{ task, listed string }{
		"without the marker":   {`<Task><RegistrationInfo/></Task>`, `\afakt\it`},
		"with it in a comment": {"<!-- " + service.Marker + " --><Task/>", `\afakt\it`},
		"with another case":    {`<Task/>`, `\Afakt\IT`},
		"that can't be read":   {service.Marker, `\afakt\it`},
	} {
		driver, system := fake("it")
		system.name, system.task = theirs.listed, theirs.task

		_, enable := driver.Enable(t.Context(), every(`C:\one.exe`))
		disable := driver.Disable(t.Context(), "it")

		kept := system.task == theirs.task && len(system.changes) == 0
		if enable == nil || disable == nil || !kept {
			t.Errorf("a task %s: %v, %v, then %v", name, enable, disable, system.changes)
		}
	}
}

func TestDefinition(t *testing.T) {
	t.Parallel()

	command := []string{
		`C:\Program Files\a&b\afaktup.exe`, "update", "a&b", `say "x"`, "<y>", "two words", `end\`,
	}
	driver, system := fake("it")

	note, err := driver.Enable(t.Context(), every(command...))
	if note != "" || err != nil {
		t.Fatal(note, err)
	}

	var got struct {
		Description string `xml:"RegistrationInfo>Description"`
		Interval    string `xml:"Triggers>TimeTrigger>Repetition>Interval"`
		Start       string `xml:"Triggers>TimeTrigger>StartBoundary"`
		User        string `xml:"Principals>Principal>UserId"`
		Logon       string `xml:"Principals>Principal>LogonType"`
		Level       string `xml:"Principals>Principal>RunLevel"`
		Instances   string `xml:"Settings>MultipleInstancesPolicy"`
		Battery     string `xml:"Settings>DisallowStartIfOnBatteries"`
		Stop        string `xml:"Settings>StopIfGoingOnBatteries"`
		Available   string `xml:"Settings>StartWhenAvailable"`
		Limit       string `xml:"Settings>ExecutionTimeLimit"`
		Command     string `xml:"Actions>Exec>Command"`
		Arguments   string `xml:"Actions>Exec>Arguments"`
	}

	decoder := xml.NewDecoder(strings.NewReader(system.task))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }

	err = decoder.Decode(&got)
	if err != nil {
		t.Fatal(err, system.task)
	}

	arguments, err := windows.DecomposeCommandLine("program " + got.Arguments)
	if err != nil || got.Command != command[0] || !slices.Equal(arguments[1:], command[1:]) {
		t.Errorf("runs %q with %q: %v", got.Command, arguments, err)
	}

	settings := []string{
		got.Description, got.Interval, got.User, got.Logon, got.Level, got.Instances,
		got.Battery, got.Stop, got.Available, got.Limit,
	}
	want := []string{
		service.Marker, "PT5M", currentUser(t), "S4U", "LeastPrivilege", "IgnoreNew",
		"false", "false", "true", "PT15M",
	}

	start, err := time.Parse("2006-01-02T15:04:05", got.Start)
	if err != nil || start.After(time.Now()) || !slices.Equal(settings, want) {
		t.Errorf("got %q from %q, want %q: %v", settings, got.Start, want, err)
	}

	system32, err := windows.GetSystemDirectory()
	if err != nil || slices.ContainsFunc(system.programs, func(program string) bool {
		return program != filepath.Join(system32, "schtasks.exe")
	}) {
		t.Errorf("ran %q: %v", system.programs, err)
	}
}

// currentUser returns the SID of the user that runs the test.
func currentUser(t *testing.T) string {
	t.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err == nil && user != nil {
		return user.User.Sid.String()
	}

	t.Fatal("find the current user:", err)

	return ""
}

func TestInvalidJob(t *testing.T) {
	t.Parallel()

	driver, system := fake("it")
	never := every(`C:\one.exe`)
	never.Every = 0

	for _, job := range []service.Job{
		every(), every("one.exe"), every(`C:\one.exe`, "\n"), every(`C:\one.exe`, "\r"),
		every("C:\\one\x00.exe"), never,
	} {
		_, err := driver.Enable(t.Context(), job)
		if err == nil || len(system.programs) > 0 {
			t.Errorf("%q: %v", job.Command, err)
		}
	}
}

// Only a process without elevation gets the advice.
func TestRefusedChange(t *testing.T) {
	t.Parallel()

	driver, system := fake("it")
	system.fail = 2 // The list, then /Create.

	_, create := driver.Enable(t.Context(), every(`C:\one.exe`))

	_, err := driver.Enable(t.Context(), every(`C:\one.exe`))
	if err != nil {
		t.Fatal(err)
	}

	system.fail = 4 // The list, the definition, /End, then /Delete.
	remove := driver.Disable(t.Context(), "it")
	plain := !windows.GetCurrentProcessToken().IsElevated()

	for _, err := range []error{create, remove} {
		if !errors.Is(err, errScheduler) ||
			strings.Contains(err.Error(), "try it in an administrator's terminal") != plain {
			t.Errorf("elevated %t: %v", !plain, err)
		}
	}
}

// Whatever schtasks prints: the driver answers true only for a task in the list, and
// never together with an error.
func FuzzEnabled(f *testing.F) {
	const list = `"\afakt\it","N/A","Ready"`

	f.Add(list, `<?xml version="1.0" encoding="UTF-16"?><Task><Settings/></Task>`, false)
	f.Add(list, `<Task><Settings><Enabled>false</Enabled></Settings></Task>`, false)
	f.Add(list, `<Task><Settings><Enabled>perhaps</Enabled></Settings></Task>`, false)
	f.Add(list, "ERROR: Access is denied.", false)
	f.Add(`"\afakt\other","N/A","Ready"`, "<Task/>", false)
	f.Add(list, "<Task/>", true)

	f.Fuzz(func(t *testing.T, list, definition string, fails bool) {
		driver := service.New()
		driver.Run = func(_ context.Context, _ string, args ...string) (string, error) {
			switch {
			case fails:
				return definition, errScheduler
			case slices.Contains(args, "/XML"):
				return definition, nil
			default:
				return list, nil
			}
		}

		on, err := driver.Enabled(t.Context(), "it")
		listed := strings.Contains(strings.ToLower(list), `"\afakt\it`)

		if on && (err != nil || !listed) || fails && err == nil || !listed && !fails && err != nil {
			t.Errorf("enabled %t, %v, from %q and %q", on, err, list, definition)
		}
	})
}

// Any order of calls, each with at most one failing command, leaves the task as the
// last successful call says. A failed call leaves the old definition or the new one.
func TestAnyOrder(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMP", temporary)

	rapid.Check(t, func(check *rapid.T) {
		driver, system := fake("it")
		want := "" // The command of the task that there has to be.

		for range rapid.IntRange(1, 12).Draw(check, "calls") {
			commands := []string{"", `C:\one.exe`, `C:\two.exe`}
			command := rapid.SampledFrom(commands).Draw(check, "command")
			system.fail = rapid.IntRange(0, 6).Draw(check, "failing command, or 0")
			before := system.task

			var err error
			if command == "" {
				err = driver.Disable(check.Context(), "it")
			} else {
				_, err = driver.Enable(check.Context(), every(command))
			}

			system.fail = 0

			switch {
			case err == nil:
				want = command
				if system.runs != (command != "") {
					check.Fatalf("%q: started %t", command, system.runs)
				}
			case system.task != before:
				if command == "" || !strings.Contains(system.task, command) {
					check.Fatalf("%q failed, and left %q: %v", command, system.task, err)
				}

				want = command
			}

			enabled, err := driver.Enabled(check.Context(), "it")
			if err != nil || enabled != (want != "") || (system.task != "") != (want != "") ||
				!strings.Contains(system.task, want) {
				check.Fatalf("want %q: enabled %t, %v, task %q", want, enabled, err, system.task)
			}
		}
	})

	left, err := os.ReadDir(temporary)
	if err != nil || len(left) > 0 {
		t.Errorf("temporary files stay: %v, %v", left, err)
	}
}

// With the real Task Scheduler, the last definition runs at once and again at its
// interval, and Disable removes the task. The log shows what Windows had.
func TestSchtasks(t *testing.T) {
	t.Parallel()

	driver := service.New()
	driver.Prefix = `\afakt-test-` + strings.ToLower(rand.Text()) + `\`
	// The task's XML and its command line both have to escape this folder.
	folder := filepath.Join(t.TempDir(), "a & b")
	program := filepath.Join(folder, "the job.exe")
	first, last := filepath.Join(folder, "first"), filepath.Join(folder, "last")
	copyTest(t, program)

	t.Cleanup(func() {
		err := driver.Disable(context.WithoutCancel(t.Context()), "updater")
		if err != nil {
			t.Error(err)
		}
	})

	for _, out := range []string{first, last} {
		command := []string{program, "-mark=" + out}

		_, err := driver.Enable(t.Context(), service.Job{
			Name: "updater", Command: command, Every: time.Minute,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	expectEnabled(t, driver, true)
	expectRuns(t, first, last)

	// The definition as its bytes arrive, and what Windows says about the task.
	t.Logf("%q", query(t, driver, "/TN", driver.Prefix+"updater", "/XML"))
	t.Log(query(t, driver, "/TN", driver.Prefix+"updater", "/V", "/FO", "LIST"))

	err := driver.Disable(t.Context(), "updater")
	if err != nil {
		t.Fatal(err)
	}

	expectEnabled(t, driver, false)

	if left := query(t, driver, "/FO", "CSV", "/NH"); strings.Contains(left, driver.Prefix) {
		t.Errorf("after Disable, the list has %s", driver.Prefix)
	}
}

func expectEnabled(t *testing.T, driver service.TaskScheduler, want bool) {
	t.Helper()

	enabled, err := driver.Enabled(t.Context(), "updater")
	if err != nil || enabled != want {
		t.Errorf("enabled: %t, %v; want %t", enabled, err, want)
	}
}

func query(t *testing.T, driver service.TaskScheduler, args ...string) string {
	t.Helper()

	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}

	program := filepath.Join(system, "schtasks.exe")

	out, err := driver.Run(t.Context(), program, append([]string{"/Query"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

// copyTest puts a copy of this test's program at path.
func copyTest(t *testing.T, path string) {
	t.Helper()

	own, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(own)

	err = errors.Join(err, os.MkdirAll(filepath.Dir(path), 0o700))
	if err == nil {
		err = os.WriteFile(path, content, 0o700)
	}

	if err != nil || !bytes.HasPrefix(content, []byte("MZ")) {
		t.Fatal("copy the test's program:", err)
	}
}

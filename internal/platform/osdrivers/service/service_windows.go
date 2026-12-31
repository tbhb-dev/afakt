// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

var _ Driver = New()

var (
	errJob     = errors.New("use an absolute command, a positive interval, and no CR, LF, or NUL")
	errNotOurs = errors.New("afaktup didn't write this task, so it stays: delete it first")
)

// TaskScheduler implements [Driver] with tasks of the current user in Task Scheduler.
// It schedules jobs, and can't control their processes yet. A task also runs while
// its user isn't signed in.
type TaskScheduler struct {
	Unsupported

	Run    func(ctx context.Context, program string, args ...string) (string, error)
	Prefix string // The folder of the tasks, such as `\afakt\`. A test has its own.
}

// New returns the driver of this system, for the current user.
func New() TaskScheduler {
	return TaskScheduler{Unsupported: Unsupported{}, Run: Run, Prefix: `\afakt\`}
}

// Enable implements [Driver]. A shorter interval than a minute becomes a minute,
// which is Task Scheduler's shortest.
func (d TaskScheduler) Enable(ctx context.Context, job Job) (string, error) {
	err := d.enable(ctx, job)
	if err != nil {
		err = fmt.Errorf("enable %s: %w", job.Name, err)
	}

	return "", err
}

// Disable implements [Driver].
func (d TaskScheduler) Disable(ctx context.Context, name string) error {
	full := d.Prefix + name

	exists, err := d.ours(ctx, full)
	if err == nil && exists {
		_, err = d.schtasks(ctx, "/End", "/TN", full)
		if err == nil {
			err = d.change(ctx, "/Delete", "/TN", full, "/F")
		}
	}

	if err != nil {
		return fmt.Errorf("disable %s: %w", name, err)
	}

	return nil
}

// Enabled implements [Driver].
func (d TaskScheduler) Enabled(ctx context.Context, name string) (bool, error) {
	found, exists, err := d.find(ctx, d.Prefix+name)
	if err != nil || !exists {
		return false, err
	}

	// A task without the setting is enabled.
	return found.Enabled == nil || *found.Enabled, nil
}

func (d TaskScheduler) enable(ctx context.Context, job Job) error {
	text, err := definition(job)
	if err != nil {
		return err
	}

	name := d.Prefix + job.Name

	exists, err := d.ours(ctx, name)
	if err != nil {
		return err
	}

	file, err := writeUTF16(text)

	defer func() { _ = os.Remove(file) }()

	if err == nil && exists {
		_, err = d.schtasks(ctx, "/End", "/TN", name)
	}

	if err == nil {
		err = d.change(ctx, "/Create", "/TN", name, "/XML", file, "/F")
	}

	if err == nil {
		_, err = d.schtasks(ctx, "/Run", "/TN", name)
	}

	return err
}

// task is the part of a task's definition that the driver reads.
type task struct {
	XMLName     xml.Name `xml:"Task"`
	Description string   `xml:"RegistrationInfo>Description"`
	Enabled     *bool    `xml:"Settings>Enabled"`
}

// find reads the definition of the task with this full name, and says whether
// there's one. It looks in the list of all tasks first: Windows translates the
// error for a single task, and its status is the same for each failure.
func (d TaskScheduler) find(ctx context.Context, name string) (task, bool, error) {
	var found task

	list, err := d.schtasks(ctx, "/Query", "/FO", "CSV", "/NH")
	if err != nil {
		return found, false, err
	}

	listed := false

	for line := range strings.Lines(list) {
		first, _, _ := strings.Cut(line, `",`)
		// Windows doesn't tell names apart by their case.
		listed = listed || strings.EqualFold(first, `"`+name)
	}

	if !listed {
		return found, false, nil
	}

	text, err := d.schtasks(ctx, "/Query", "/TN", name, "/XML")
	if err != nil {
		return found, true, err
	}

	// The declaration says UTF-16, but a pipe gets the console's code page. The
	// parts that the driver reads are ASCII.
	decoder := xml.NewDecoder(bytes.NewReader(bytes.ToValidUTF8([]byte(text), []byte("?"))))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }

	err = decoder.Decode(&found)
	if err != nil {
		err = fmt.Errorf("read the task %s: %w", name, err)
	}

	return found, true, err
}

// ours says whether the task exists, and fails for one that afaktup didn't write.
func (d TaskScheduler) ours(ctx context.Context, name string) (bool, error) {
	found, exists, err := d.find(ctx, name)
	if err == nil && exists && !strings.Contains(found.Description, Marker) {
		err = fmt.Errorf("%s: %w", name, errNotOurs)
	}

	return exists, err
}

// change runs a command that writes, which Windows may refuse without elevation.
func (d TaskScheduler) change(ctx context.Context, args ...string) error {
	_, err := d.schtasks(ctx, args...)
	if err != nil && !windows.GetCurrentProcessToken().IsElevated() {
		err = fmt.Errorf("%w: try it in an administrator's terminal", err)
	}

	return err
}

func (d TaskScheduler) schtasks(ctx context.Context, args ...string) (string, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", fmt.Errorf("find schtasks.exe: %w", err)
	}

	return d.Run(ctx, filepath.Join(system, "schtasks.exe"), args...)
}

// definition returns the job's task as Task Scheduler's XML.
func definition(job Job) (string, error) {
	if len(job.Command) == 0 || !filepath.IsAbs(job.Command[0]) || job.Every <= 0 ||
		strings.ContainsAny(strings.Join(job.Command, ""), "\r\n\x00") {
		return "", errJob
	}

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("find the current user: %w", err)
	}

	arguments := make([]string, len(job.Command)-1)
	for i, argument := range job.Command[1:] {
		arguments[i] = windows.EscapeArg(argument)
	}

	escape := func(text string) string {
		var escaped bytes.Buffer

		_ = xml.EscapeText(&escaped, []byte(text)) // A buffer takes everything.

		return escaped.String()
	}

	// The start is in the past, so that the task repeats from now on.
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>%s</Description>
  </RegistrationInfo>
  <Triggers>
    <TimeTrigger>
      <Repetition>
        <Interval>PT%dM</Interval>
      </Repetition>
      <StartBoundary>2000-01-01T00:00:00</StartBoundary>
    </TimeTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>S4U</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT15M</ExecutionTimeLimit>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
    </Exec>
  </Actions>
</Task>
`, escape(Marker), (job.Every+time.Minute-1)/time.Minute, user.User.Sid,
		escape(job.Command[0]), escape(strings.Join(arguments, " "))), nil
}

// writeUTF16 writes the text to a new temporary file, as Task Scheduler reads it,
// and returns the file's path.
func writeUTF16(text string) (string, error) {
	file, err := os.CreateTemp("", "afakt-task-*.xml")
	if err != nil {
		return "", fmt.Errorf("write the task: %w", err)
	}

	content := []byte{0xff, 0xfe} // The mark of little-endian UTF-16.
	for _, unit := range utf16.Encode([]rune(text)) {
		content = binary.LittleEndian.AppendUint16(content, unit)
	}

	_, err = file.Write(content)

	err = errors.Join(err, file.Close())
	if err != nil {
		err = fmt.Errorf("write the task: %w", err)
	}

	return file.Name(), err
}

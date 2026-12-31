// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package jobobject

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs this to know how windows.NTStatus is used.
var _ error = windows.NTStatus(0)

// What a job's completion port says when Windows refused memory, from winnt.h.
const (
	processMemoryMessage = 9  // JOB_OBJECT_MSG_PROCESS_MEMORY_LIMIT
	jobMemoryMessage     = 10 // JOB_OBJECT_MSG_JOB_MEMORY_LIMIT
)

// The keys of what arrives on the port: the job's messages, and Close's own.
const (
	jobKey = iota + 1
	closeKey
)

// Limits says what a job allows. A zero value sets no limit.
type Limits struct {
	// Memory is the most bytes that the processes in the job may commit together.
	Memory uintptr
	// Processes is the most processes that the job holds at once.
	Processes uint32
}

// association is JOBOBJECT_ASSOCIATE_COMPLETION_PORT.
type association struct {
	key  uintptr
	port windows.Handle
}

// Limited is a job with limits, which tells when Windows refused memory.
type Limited struct {
	job, port windows.Handle
	exceeded  chan struct{}
	watched   chan struct{}
	closing   sync.Once
	failed    error
}

// NewLimited makes a job as [New] does, with limits.
func NewLimited(limits Limits) (*Limited, error) {
	job, err := New()
	if err != nil {
		return nil, err
	}

	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf("create a completion port: %w", err),
			windows.CloseHandle(job),
		)
	}

	err = configure(job, port, limits)
	if err != nil {
		return nil, errors.Join(err, windows.CloseHandle(job), windows.CloseHandle(port))
	}

	made := &Limited{
		job: job, port: port, exceeded: make(chan struct{}), watched: make(chan struct{}),
		closing: sync.Once{}, failed: nil,
	}

	go made.watch()

	return made, nil
}

func configure(job, port windows.Handle, limits Limits) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

	flags := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	if limits.Memory != 0 {
		flags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		info.JobMemoryLimit = limits.Memory
	}

	if limits.Processes != 0 {
		flags |= windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
		info.BasicLimitInformation.ActiveProcessLimit = limits.Processes
	}

	info.BasicLimitInformation.LimitFlags = flags

	// The port comes first, so that no message of a limit is lost.
	told := association{key: jobKey, port: port}

	_, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectAssociateCompletionPortInformation,
		uintptr(unsafe.Pointer(&told)),
		uint32(unsafe.Sizeof(told)),
	)
	if err != nil {
		return fmt.Errorf("associate the job's completion port: %w", err)
	}

	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		return fmt.Errorf("limit the job: %w", err)
	}

	return nil
}

// Add puts process into the job. What it took before counts against the limits from here on.
func (j *Limited) Add(process *os.Process) error {
	var assigned error

	err := process.WithHandle(func(handle uintptr) {
		assigned = assign(j.job, windows.Handle(handle))
	})

	err = errors.Join(err, assigned)
	if err != nil {
		return fmt.Errorf("put process %d into the job: %w", process.Pid, err)
	}

	return nil
}

// assign puts the process of handle into job. A handle of [os.FindProcess] lacks the rights for that, so this asks
// for them.
func assign(job, handle windows.Handle) error {
	var own windows.Handle

	err := windows.DuplicateHandle(windows.CurrentProcess(), handle, windows.CurrentProcess(), &own,
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, 0)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(windows.AssignProcessToJobObject(job, own), windows.CloseHandle(own))
}

// Exceeded closes once a process in the job asked for more memory than the job allows. Windows only refuses the
// memory, and a program may then hang, so the caller ends the process.
func (j *Limited) Exceeded() <-chan struct{} { return j.exceeded }

// Close gives the job back, which ends what's still in it. Once it returns, Exceeded is closed if the job ever said
// that it refused memory before Close.
func (j *Limited) Close() error {
	j.closing.Do(func() {
		// The job's messages arrive in order, so the watcher reads each one that's there before this one.
		posted := windows.PostQueuedCompletionStatus(j.port, 0, closeKey, nil)
		if posted == nil {
			<-j.watched
		}

		// A port that's closed ends the watcher's wait too.
		j.failed = errors.Join(posted, windows.CloseHandle(j.job), windows.CloseHandle(j.port))
	})

	return j.failed
}

func (j *Limited) watch() {
	defer close(j.watched)

	told := false

	for {
		var (
			message uint32
			key     uintptr
			// For a job's message, this is a process ID and no address, so Go mustn't take it for a pointer.
			process uintptr
		)

		err := windows.GetQueuedCompletionStatus(j.port, &message, &key,
			(**windows.Overlapped)(unsafe.Pointer(&process)), windows.INFINITE)
		if err != nil || key == closeKey {
			return
		}

		if !told && (message == jobMemoryMessage || message == processMemoryMessage) {
			told = true

			close(j.exceeded)
		}
	}
}

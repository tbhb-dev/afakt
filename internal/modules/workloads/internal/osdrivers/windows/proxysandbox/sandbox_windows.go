// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxysandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var (
	userenv       = windows.NewLazySystemDLL("userenv.dll")
	createProfile = userenv.NewProc("CreateAppContainerProfile")
	deleteProfile = userenv.NewProc("DeleteAppContainerProfile")
	deriveProfile = userenv.NewProc("DeriveAppContainerSidFromAppContainerName")
	deriveNamed   = windows.NewLazySystemDLL("kernelbase.dll").
			NewProc("DeriveCapabilitySidsFromName")
)

const (
	profilePrefix = "afakt."
	// maxProfileName is the most characters of an AppContainer's name.
	maxProfileName = 64
	alreadyExists  = 0x800700b7 // HRESULT_FROM_WIN32(ERROR_ALREADY_EXISTS)

	// Attributes of a process's start, from winbase.h.
	securityCapabilities = 0x20009
	childProcessPolicy   = 0x2000e
	allPackagesPolicy    = 0x2000f
	attributes           = 4

	// Their values, from winnt.h.
	childRestricted   = 1
	allPackagesOptOut = 1       // It makes the AppContainer a less privileged one.
	noWin32k          = 1 << 28 // No win32k system call, always.
)

// The capabilities of the sandbox. The first two give it a network. Without registryRead, Windows sockets don't start.
const (
	internetClient             = "S-1-15-3-1"
	privateNetworkClientServer = "S-1-15-3-3"
	registryRead               = "registryRead"
)

var (
	errName    = errors.New("the instance's ID can't name an AppContainer")
	errHResult = errors.New("Windows refused")
	errNoSID   = errors.New("Windows names no SID for the capability")
)

// Sandbox is the AppContainer of one boot of one workload.
type Sandbox struct {
	name    string
	program string
	sid     *windows.SID
}

// New makes the AppContainer profile of instance, in which [Sandbox.Start] starts program. Delete removes it.
//
// The profile gets no access to any file, not even to program: Windows opens that with the rights of this process,
// and the program is one file that reads no other one at its start.
func New(instance, program string) (*Sandbox, error) {
	name := profilePrefix + instance
	if instance == "" || len(name) > maxProfileName {
		return nil, fmt.Errorf("%w: %q", errName, instance)
	}

	sid, err := profile(name)
	if err != nil {
		return nil, fmt.Errorf("make the AppContainer profile: %w", err)
	}

	return &Sandbox{name: name, program: program, sid: sid}, nil
}

// profile makes the profile called name, or takes the one that a crash left.
func profile(name string) (*windows.SID, error) {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errName, err)
	}

	err = userenv.Load()
	if err != nil {
		return nil, errors.Join(err)
	}

	var sid *windows.SID

	text := uintptr(unsafe.Pointer(wide))
	result, _, _ := createProfile.Call(text, text, text, 0, 0, uintptr(unsafe.Pointer(&sid)))

	if uint32(result) == alreadyExists {
		result, _, _ = deriveProfile.Call(text, uintptr(unsafe.Pointer(&sid)))
	}

	err = hresult(result)
	if err != nil {
		return nil, err
	}

	// Windows allocated the SID, and it's freed here once Go has a copy.
	defer func() { _ = windows.FreeSid(sid) }()

	return sid.Copy()
}

func hresult(result uintptr) error {
	if int32(result) < 0 {
		return fmt.Errorf("%w: HRESULT 0x%08x", errHResult, uint32(result))
	}

	return nil
}

// Delete removes the profile with its folder. Call it once the proxy has ended.
func (s *Sandbox) Delete() error {
	name, err := windows.UTF16PtrFromString(s.name)
	if err != nil {
		return errors.Join(err)
	}

	result, _, _ := deleteProfile.Call(uintptr(unsafe.Pointer(name)))

	return hresult(result)
}

// Start starts the program in the AppContainer. It inherits input as its standard input, and log as its standard
// output and error, and nothing else. Its environment has only what Windows needs, and its working folder is
// System32, so that no handle to a folder of this process goes along.
func (s *Sandbox) Start(input, log *os.File) (*os.Process, error) {
	in, err := inheritable(input)
	if err != nil {
		return nil, err
	}

	defer func() { _ = windows.CloseHandle(in) }()

	out, err := inheritable(log)
	if err != nil {
		return nil, err
	}

	defer func() { _ = windows.CloseHandle(out) }()

	handles := [2]windows.Handle{in, out}

	list, err := confinement(s.sid, &handles)
	if err != nil {
		return nil, err
	}

	defer list.Delete()

	return create(s.program, list.List(), handles)
}

// inheritable returns a copy of file's handle that a child may inherit.
func inheritable(file *os.File) (windows.Handle, error) {
	var copied windows.Handle

	err := windows.DuplicateHandle(
		windows.CurrentProcess(),
		windows.Handle(file.Fd()),
		windows.CurrentProcess(),
		&copied,
		0,
		true,
		windows.DUPLICATE_SAME_ACCESS,
	)
	if err != nil {
		return 0, fmt.Errorf("copy a handle for the program: %w", err)
	}

	return copied, nil
}

// confinement is the list of attributes that shut a new process in. It passes on handles alone.
func confinement(
	sid *windows.SID,
	handles *[2]windows.Handle,
) (*windows.ProcThreadAttributeListContainer, error) {
	capabilities, err := capabilities()
	if err != nil {
		return nil, err
	}

	// SECURITY_CAPABILITIES of winnt.h.
	security := &struct {
		sid             *windows.SID
		capabilities    *windows.SIDAndAttributes
		count, reserved uint32
	}{sid, &capabilities[0], uint32(len(capabilities)), 0}
	optOut, child, mitigation := uint32(
		allPackagesOptOut,
	), uint32(
		childRestricted,
	), uint64(
		noWin32k,
	)

	list, err := windows.NewProcThreadAttributeList(attributes + 1)
	if err != nil {
		return nil, fmt.Errorf("make the program's attributes: %w", err)
	}

	for _, attribute := range []struct {
		name  uintptr
		value unsafe.Pointer
		size  uintptr
	}{
		{windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(handles), unsafe.Sizeof(*handles)},
		{securityCapabilities, unsafe.Pointer(security), unsafe.Sizeof(*security)},
		{allPackagesPolicy, unsafe.Pointer(&optOut), unsafe.Sizeof(optOut)},
		{childProcessPolicy, unsafe.Pointer(&child), unsafe.Sizeof(child)},
		{windows.PROC_THREAD_ATTRIBUTE_MITIGATION_POLICY, unsafe.Pointer(&mitigation), unsafe.Sizeof(mitigation)},
	} {
		err = list.Update(attribute.name, attribute.value, attribute.size)
		if err != nil {
			list.Delete()

			return nil, fmt.Errorf("set the program's attribute %#x: %w", attribute.name, err)
		}
	}

	return list, nil
}

func capabilities() ([]windows.SIDAndAttributes, error) {
	sids := make([]*windows.SID, 0, 3)

	for _, text := range []string{internetClient, privateNetworkClientServer} {
		sid, err := windows.StringToSid(text)
		if err != nil {
			return nil, fmt.Errorf("read the capability %s: %w", text, err)
		}

		sids = append(sids, sid)
	}

	sid, err := named(registryRead)
	if err != nil {
		return nil, fmt.Errorf("find the capability %s: %w", registryRead, err)
	}

	enabled := make([]windows.SIDAndAttributes, 0, len(sids)+1)
	for _, sid := range append(sids, sid) {
		enabled = append(
			enabled,
			windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_ENABLED},
		)
	}

	return enabled, nil
}

// named is the SID of the capability that only has a name.
func named(capability string) (*windows.SID, error) {
	wide, err := windows.UTF16PtrFromString(capability)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = deriveNamed.Find()
	if err != nil {
		return nil, errors.Join(err)
	}

	var (
		groups, sids         **windows.SID
		groupCount, sidCount uint32
	)

	done, _, failed := deriveNamed.Call(uintptr(unsafe.Pointer(wide)),
		uintptr(unsafe.Pointer(&groups)), uintptr(unsafe.Pointer(&groupCount)),
		uintptr(unsafe.Pointer(&sids)), uintptr(unsafe.Pointer(&sidCount)))
	if done == 0 {
		return nil, errors.Join(failed)
	}

	defer free(groups, groupCount)
	defer free(sids, sidCount)

	if sidCount == 0 || sids == nil {
		return nil, errNoSID
	}

	return (*sids).Copy()
}

// free gives back an array of SIDs that Windows allocated.
func free(sids **windows.SID, count uint32) {
	for _, sid := range unsafe.Slice(sids, count) {
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(sid)))
	}

	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(sids)))
}

// environment is what Windows needs to start a program in an AppContainer, which sets the folders to its own.
// It asks Windows rather than the supervisor's environment, which carries none of these variables.
func environment() ([]uint16, error) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return nil, fmt.Errorf("find LocalAppData: %w", err)
	}

	root, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, fmt.Errorf("find Windows: %w", err)
	}

	temp := filepath.Join(local, "Temp")

	var block []uint16

	// Windows wants them in this order.
	for _, setting := range []struct{ name, value string }{
		{"LOCALAPPDATA", local},
		{"SystemRoot", root},
		{"TEMP", temp},
		{"TMP", temp},
	} {
		variable, err := windows.UTF16FromString(setting.name + "=" + setting.value)
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", setting.name, err)
		}

		block = append(block, variable...)
	}

	return append(block, 0), nil
}

func create(
	program string, list *windows.ProcThreadAttributeList, handles [2]windows.Handle,
) (*os.Process, error) {
	application, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return nil, fmt.Errorf("name the program: %w", err)
	}

	line, err := windows.UTF16PtrFromString(syscall.EscapeArg(program))
	if err != nil {
		return nil, fmt.Errorf("name the program: %w", err)
	}

	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, fmt.Errorf("find System32: %w", err)
	}

	folder, err := windows.UTF16PtrFromString(system)
	if err != nil {
		return nil, fmt.Errorf("name System32: %w", err)
	}

	env, err := environment()
	if err != nil {
		return nil, err
	}

	var (
		startup windows.StartupInfoEx
		made    windows.ProcessInformation
	)

	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput, startup.StdOutput, startup.StdErr = handles[0], handles[1], handles[1]
	startup.ProcThreadAttributeList = list

	// Detached: the program needs no console, whose host would be a second process.
	err = windows.CreateProcess(
		application,
		line,
		nil,
		nil,
		true,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.DETACHED_PROCESS|windows.CREATE_UNICODE_ENVIRONMENT,
		&env[0],
		folder,
		&startup.StartupInfo,
		&made,
	)
	if err != nil {
		return nil, fmt.Errorf("create the process: %w", err)
	}

	// The handle keeps the process's ID its own until os has a handle too.
	defer func() {
		_ = windows.CloseHandle(made.Thread)
		_ = windows.CloseHandle(made.Process)
	}()

	process, err := os.FindProcess(int(made.ProcessId))
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf("open the process: %w", err),
			windows.TerminateProcess(made.Process, 1),
		)
	}

	return process, nil
}

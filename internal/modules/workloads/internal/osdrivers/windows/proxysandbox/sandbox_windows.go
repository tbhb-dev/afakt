// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxysandbox

import (
	"errors"
	"fmt"
	"os"
	"runtime"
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
	deriveNamed   = windows.NewLazySystemDLL("kernelbase.dll").NewProc("DeriveCapabilitySidsFromName")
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

// New makes the AppContainer profile of instance, and lets it read and run program, which is all that it gets of the
// files. Delete gives both back.
func New(instance, program string) (*Sandbox, error) {
	name := profilePrefix + instance
	if instance == "" || len(name) > maxProfileName {
		return nil, fmt.Errorf("%w: %q", errName, instance)
	}

	sid, err := profile(name)
	if err != nil {
		return nil, fmt.Errorf("make the AppContainer profile: %w", err)
	}

	made := &Sandbox{name: name, program: program, sid: sid}

	err = access(program, sid, windows.GRANT_ACCESS)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("let the AppContainer run the program: %w", err), made.Delete())
	}

	return made, nil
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

// Delete takes the program's grant back, and deletes the profile with its folder. Call it once the proxy has ended.
func (s *Sandbox) Delete() error {
	err := access(s.program, s.sid, windows.REVOKE_ACCESS)

	wide, invalid := windows.UTF16PtrFromString(s.name)
	if invalid != nil {
		return errors.Join(err, invalid)
	}

	result, _, _ := deleteProfile.Call(uintptr(unsafe.Pointer(wide)))

	return errors.Join(err, hresult(result))
}

// access grants sid the right to read and run the file at path, or takes each of its rights back. Other supervisors
// change the same file, so one does it at a time.
func access(path string, sid *windows.SID, mode windows.ACCESS_MODE) error {
	name, err := windows.UTF16PtrFromString(`Local\afakt-proxy-grant`)
	if err != nil {
		return errors.Join(err)
	}

	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("make the lock of the program's access list: %w", err)
	}

	defer func() { _ = windows.CloseHandle(mutex) }()

	// A mutex belongs to a thread.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	// A holder that was killed leaves the lock to the next one, which is WAIT_ABANDONED.
	_, err = windows.WaitForSingleObject(mutex, windows.INFINITE)
	if err != nil {
		return fmt.Errorf("lock the program's access list: %w", err)
	}

	defer func() { _ = windows.ReleaseMutex(mutex) }()

	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read the program's access list: %w", err)
	}

	before, _, err := descriptor.DACL()
	if err != nil {
		return fmt.Errorf("read the program's access list: %w", err)
	}

	after, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE,
		AccessMode:        mode,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			MultipleTrustee: nil, MultipleTrusteeOperation: windows.NO_MULTIPLE_TRUSTEE,
			TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, before)
	if err != nil {
		return fmt.Errorf("change the program's access list: %w", err)
	}

	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
		nil, nil, after, nil)
	if err != nil {
		return fmt.Errorf("write the program's access list: %w", err)
	}

	return nil
}

// Start starts the program in the AppContainer. It inherits input as its standard input, and log as its standard
// output and error, and nothing else. Its environment has only what Windows needs, and its working folder is
// System32, so that no handle to a folder of this process goes along.
func (s *Sandbox) Start(input, log *os.File) (*os.Process, error) {
	handles, closeHandles, err := inheritable(input, log)
	if err != nil {
		return nil, err
	}

	defer closeHandles()

	list, err := confinement(s.sid, handles)
	if err != nil {
		return nil, err
	}

	defer list.Delete()

	return create(s.program, list.List(), handles)
}

// inheritable returns copies of input and log that a child may inherit, and what closes them.
func inheritable(input, log *os.File) ([]windows.Handle, func(), error) {
	handles := make([]windows.Handle, 0, 2)
	closeHandles := func() {
		for _, handle := range handles {
			_ = windows.CloseHandle(handle)
		}
	}

	for _, file := range []*os.File{input, log} {
		var copied windows.Handle

		err := windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(file.Fd()), windows.CurrentProcess(),
			&copied, 0, true, windows.DUPLICATE_SAME_ACCESS)
		if err != nil {
			closeHandles()

			return nil, nil, fmt.Errorf("copy a handle for the program: %w", err)
		}

		handles = append(handles, copied)
	}

	return handles, closeHandles, nil
}

// confinement is the list of attributes that shut a new process in. It passes on handles alone.
func confinement(sid *windows.SID, handles []windows.Handle) (*windows.ProcThreadAttributeListContainer, error) {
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
	optOut, child, mitigation := uint32(allPackagesOptOut), uint32(childRestricted), uint64(noWin32k)

	list, err := windows.NewProcThreadAttributeList(attributes + 1)
	if err != nil {
		return nil, fmt.Errorf("make the program's attributes: %w", err)
	}

	for _, attribute := range []struct {
		name  uintptr
		value unsafe.Pointer
		size  uintptr
	}{
		{windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]),
			uintptr(len(handles)) * unsafe.Sizeof(handles[0])},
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
		enabled = append(enabled, windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_ENABLED})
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

	if sidCount == 0 {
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
func environment() ([]uint16, error) {
	var block []uint16

	// Windows wants them in this order.
	for _, name := range []string{"LOCALAPPDATA", "SystemRoot", "TEMP", "TMP"} {
		variable, err := windows.UTF16FromString(name + "=" + os.Getenv(name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}

		block = append(block, variable...)
	}

	return append(block, 0), nil
}

func create(
	program string, list *windows.ProcThreadAttributeList, handles []windows.Handle,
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
	err = windows.CreateProcess(application, line, nil, nil, true,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.DETACHED_PROCESS|windows.CREATE_UNICODE_ENVIRONMENT,
		&env[0], folder, &startup.StartupInfo, &made)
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
		return nil, errors.Join(fmt.Errorf("open the process: %w", err), windows.TerminateProcess(made.Process, 1))
	}

	return process, nil
}

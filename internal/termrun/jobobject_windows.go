//go:build windows

package termrun

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// kernel32 的 Job Object 相關函式（與 internal/runner 同構，標準庫 syscall.NewLazyDLL，
// 不引入 golang.org/x/sys）。
var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
)

const (
	processSetQuota  = 0x0100
	processTerminate = 0x0001

	jobObjectExtendedLimitInformationClass = 9
	jobObjectLimitKillOnJobClose           = 0x2000
)

// jobObjectBasicLimitInformation 對應 JOBOBJECT_BASIC_LIMIT_INFORMATION。
type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

// ioCounters 對應 IO_COUNTERS。
type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

// jobObjectExtendedLimitInformation 對應 JOBOBJECT_EXTENDED_LIMIT_INFORMATION。
type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// createKillOnCloseJob 建立並設定 KILL_ON_JOB_CLOSE 的 Job Object。
func createKillOnCloseJob() (syscall.Handle, error) {
	handle, _, callErr := procCreateJobObjectW.Call(0, 0)
	if handle == 0 {
		return 0, fmt.Errorf("termrun: CreateJobObjectW 失敗：%w", callErr)
	}
	limits := jobObjectExtendedLimitInformation{}
	limits.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	ok, _, setErr := procSetInformationJobObject.Call(
		handle,
		uintptr(jobObjectExtendedLimitInformationClass),
		uintptr(unsafe.Pointer(&limits)),
		unsafe.Sizeof(limits),
	)
	if ok == 0 {
		_, _, _ = procCloseHandle.Call(handle)
		return 0, fmt.Errorf("termrun: SetInformationJobObject 失敗：%w", setErr)
	}
	return syscall.Handle(handle), nil
}

// assignProcessToJob 把指定 PID 的進程加入 Job Object。
func assignProcessToJob(job syscall.Handle, pid int) error {
	processHandle, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("termrun: OpenProcess(%d) 失敗：%w", pid, err)
	}
	defer func() {
		if closeErr := syscall.CloseHandle(processHandle); closeErr != nil {
			fmt.Fprintf(os.Stderr, "termrun: CloseHandle 失敗：%v\n", closeErr)
		}
	}()
	ok, _, callErr := procAssignProcessToJobObject.Call(uintptr(job), uintptr(processHandle))
	if ok == 0 {
		return fmt.Errorf("termrun: AssignProcessToJobObject 失敗：%w", callErr)
	}
	return nil
}

// terminateJob 終止 Job Object 內所有進程。
func terminateJob(job syscall.Handle) error {
	ok, _, callErr := procTerminateJobObject.Call(uintptr(job), 1)
	if ok == 0 {
		return fmt.Errorf("termrun: TerminateJobObject 失敗：%w", callErr)
	}
	return nil
}

// closeHandle 關閉核心物件 handle。
func closeHandle(handle syscall.Handle) error {
	ok, _, callErr := procCloseHandle.Call(uintptr(handle))
	if ok == 0 {
		return fmt.Errorf("termrun: CloseHandle 失敗：%w", callErr)
	}
	return nil
}

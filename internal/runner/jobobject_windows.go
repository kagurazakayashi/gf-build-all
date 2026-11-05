//go:build windows

package runner

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// kernel32 的 Job Object 相關函式。一律使用標準庫 syscall.NewLazyDLL，
// 不引入 golang.org/x/sys（T7 任務約束）。
var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
)

const (
	// processSetQuota / processTerminate 是 OpenProcess 需要的存取權限。
	processSetQuota  = 0x0100
	processTerminate = 0x0001

	// jobObjectExtendedLimitInformationClass 是 JOBOBJECTINFOCLASS 列舉值。
	jobObjectExtendedLimitInformationClass = 9

	// jobObjectLimitKillOnJobClose 讓 Job handle 關閉時終止其內所有進程。
	jobObjectLimitKillOnJobClose = 0x2000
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

// createKillOnCloseJob 建立 Job Object 並設定 JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE。
func createKillOnCloseJob() (syscall.Handle, error) {
	handle, _, callErr := procCreateJobObjectW.Call(0, 0)
	if handle == 0 {
		return 0, fmt.Errorf("runner: CreateJobObjectW 失敗：%w", callErr)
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
		_, _, closeErr := procCloseHandle.Call(handle)
		if closeErr != nil {
			return 0, fmt.Errorf("runner: SetInformationJobObject 失敗：%w（關閉 handle 亦失敗：%v）", setErr, closeErr)
		}
		return 0, fmt.Errorf("runner: SetInformationJobObject 失敗：%w", setErr)
	}
	return syscall.Handle(handle), nil
}

// assignProcessToJob 把指定 PID 的進程加入 Job Object。
func assignProcessToJob(job syscall.Handle, pid int) error {
	processHandle, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("runner: OpenProcess(%d) 失敗：%w", pid, err)
	}
	defer func() {
		if closeErr := syscall.CloseHandle(processHandle); closeErr != nil {
			// 關閉 process handle 失敗不影響主流程，僅記錄。
			fmt.Fprintf(os.Stderr, "runner: CloseHandle 失敗：%v\n", closeErr)
		}
	}()
	ok, _, callErr := procAssignProcessToJobObject.Call(uintptr(job), uintptr(processHandle))
	if ok == 0 {
		return fmt.Errorf("runner: AssignProcessToJobObject 失敗：%w", callErr)
	}
	return nil
}

// terminateJob 終止 Job Object 內的所有進程。
func terminateJob(job syscall.Handle) error {
	ok, _, callErr := procTerminateJobObject.Call(uintptr(job), 1)
	if ok == 0 {
		return fmt.Errorf("runner: TerminateJobObject 失敗：%w", callErr)
	}
	return nil
}

// closeHandle 關閉核心物件 handle。
func closeHandle(handle syscall.Handle) error {
	ok, _, callErr := procCloseHandle.Call(uintptr(handle))
	if ok == 0 {
		return fmt.Errorf("runner: CloseHandle 失敗：%w", callErr)
	}
	return nil
}

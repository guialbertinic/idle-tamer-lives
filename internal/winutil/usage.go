package winutil

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
)

// CPU is a reading of the computer's processor time; two readings give
// the use in between.
type CPU struct{ idle, total uint64 }

func ReadCPU() CPU {
	var idle, kernel, user windows.Filetime
	r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return CPU{}
	}
	ft := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return CPU{idle: ft(idle), total: ft(kernel) + ft(user)} // kernel time includes idle
}

// Percent is the computer's processor use between two readings.
func (c CPU) Percent(before CPU) float64 {
	t, i := c.total-before.total, c.idle-before.idle
	if before.total == 0 || t == 0 || i > t {
		return 0
	}
	return float64(t-i) / float64(t) * 100
}

// Memory returns the computer's memory in use and in total, in bytes.
func Memory() (used, total uint64) {
	var m struct {
		Length, MemoryLoad                     uint32
		TotalPhys, AvailPhys                   uint64
		TotalPageFile, AvailPageFile           uint64
		TotalVirtual, AvailVirtual, AvailExtVi uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0
	}
	return m.TotalPhys - m.AvailPhys, m.TotalPhys
}

// TreeMemory returns the memory of each listed process together with
// everything it started (its browser engine), in bytes. It counts each
// process's private working set, like Task Manager's "Memory" column, so
// what they share is not counted twice.
func TreeMemory(roots []int) map[int]uint64 {
	out := map[int]uint64{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		parent[pe.ProcessID] = pe.ParentProcessID
	}
	isRoot := map[uint32]int{}
	for _, r := range roots {
		isRoot[uint32(r)] = r
	}
	for pid := range parent {
		// Walk up to a root (a few levels at most).
		p, root := pid, -1
		for i := 0; i < 6; i++ {
			if r, ok := isRoot[p]; ok {
				root = r
				break
			}
			q, ok := parent[p]
			if !ok || q == p || q == 0 {
				break
			}
			p = q
		}
		if root >= 0 {
			out[root] += privateBytes(pid)
		}
	}
	return out
}

func privateBytes(pid uint32) uint64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var c struct {
		Cb                         uint32
		PageFaultCount             uint32
		PeakWorkingSetSize         uintptr
		WorkingSetSize             uintptr
		QuotaPeakPagedPoolUsage    uintptr
		QuotaPagedPoolUsage        uintptr
		QuotaPeakNonPagedPoolUsage uintptr
		QuotaNonPagedPoolUsage     uintptr
		PagefileUsage              uintptr
		PeakPagefileUsage          uintptr
		PrivateUsage               uintptr
		PrivateWorkingSetSize      uintptr // PROCESS_MEMORY_COUNTERS_EX2 (newer Windows 10 and 11)
		SharedCommitUsage          uint64
	}
	c.Cb = uint32(unsafe.Sizeof(c))
	if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb)); r != 0 {
		return uint64(c.PrivateWorkingSetSize)
	}
	c.Cb = uint32(unsafe.Offsetof(c.PrivateWorkingSetSize)) // older Windows: the private memory in use
	if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb)); r != 0 {
		return uint64(c.PrivateUsage)
	}
	return 0
}

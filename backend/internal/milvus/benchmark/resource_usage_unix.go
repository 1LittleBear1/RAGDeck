//go:build !windows

package benchmark

import (
	"runtime"
	"syscall"
)

// resourceSnapshot Unix 平台进程资源快照，记录 CPU 时间和堆内存使用量。
type resourceSnapshot struct {
	userMS  int64
	sysMS   int64
	allocMB float64
	sysMB   float64
}

// captureResourceSnapshot 通过 getrusage 系统调用采集当前进程的 CPU 和内存快照。
func captureResourceSnapshot() resourceSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	var usage syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &usage)

	return resourceSnapshot{
		userMS:  timevalMilliseconds(usage.Utime),
		sysMS:   timevalMilliseconds(usage.Stime),
		allocMB: float64(mem.Alloc) / 1024.0 / 1024.0,
		sysMB:   float64(mem.Sys) / 1024.0 / 1024.0,
	}
}

// timevalMilliseconds 将 syscall.Timeval 转换为毫秒。
func timevalMilliseconds(tv syscall.Timeval) int64 {
	return tv.Sec*1000 + int64(tv.Usec)/1000
}

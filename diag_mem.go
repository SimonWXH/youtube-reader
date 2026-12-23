package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// memorySnapshot holds a live point-in-time memory sample for the current process.
type memorySnapshot struct {
	RSSBytes   uint64
	HeapAlloc  uint64
	HeapSys    uint64
	HeapInuse  uint64
	StackInuse uint64
	Sys        uint64
	NumGC      uint32
}

func sampleProcessMemory() memorySnapshot {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return memorySnapshot{
		RSSBytes:   sampleProcessRSSBytes(),
		HeapAlloc:  ms.HeapAlloc,
		HeapSys:    ms.HeapSys,
		HeapInuse:  ms.HeapInuse,
		StackInuse: ms.StackInuse,
		Sys:        ms.Sys,
		NumGC:      ms.NumGC,
	}
}

func sampleProcessRSSBytes() uint64 {
	pid := strconv.Itoa(os.Getpid())
	out, err := exec.Command("ps", "-o", "rss=", "-p", pid).Output()
	if err == nil {
		if kb, parseErr := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64); parseErr == nil && kb > 0 {
			return kb * 1024
		}
	}
	var rusage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &rusage); err == nil && rusage.Maxrss > 0 {
		if runtime.GOOS == "darwin" {
			return uint64(rusage.Maxrss)
		}
		return uint64(rusage.Maxrss) * 1024
	}
	return 0
}

func formatBytesMIB(bytes uint64) string {
	mib := float64(bytes) / (1024 * 1024)
	return fmt.Sprintf("%.1f MB", mib)
}

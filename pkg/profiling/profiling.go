package profiling

import (
	"log"
	"net/http"
	_ "net/http/pprof"
	"runtime"
	"time"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
)

func MonitorMemory(lc logger.LoggingClient) {
	var mem runtime.MemStats
	for {
		runtime.ReadMemStats(&mem)

		// Active memory usage
		lc.Infof("Memory Profile - Current Heap In-Use: %d MiB (bytes currently allocated and not yet freed)",
			mem.HeapAlloc/1024/1024)

		lc.Infof("Memory Profile - Current Stack In-Use: %d KiB / %.2f MiB (memory used by %d goroutines)",
			mem.StackInuse/1024,
			float64(mem.StackInuse)/1024/1024,
			runtime.NumGoroutine())

		// System memory breakdown
		lc.Infof("Memory Profile - Total System Memory: %d MiB | Total Heap Objects: %d | GC Cycles: %d",
			mem.Sys/1024/1024, mem.HeapObjects, mem.NumGC)

		// Show the breakdown of where system memory goes
		lc.Infof("Memory Profile - System Memory Breakdown:")
		lc.Infof("  └─ Heap System: %d MiB (total heap obtained from OS, including free/cached)",
			mem.HeapSys/1024/1024)
		lc.Infof("  └─ Heap Idle: %d MiB (free heap memory cached for reuse)",
			mem.HeapIdle/1024/1024)
		lc.Infof("  └─ Stack System: %0.2f MiB (total stack memory from OS)",
			float64(mem.StackSys)/1024/1024)
		lc.Infof("  └─ GC Metadata: %d MiB (garbage collector structures)",
			mem.GCSys/1024/1024)
		lc.Infof("  └─ Other System: %d MiB (allocator overhead, spans, etc.)",
			mem.OtherSys/1024/1024)

		if mem.NumGC > 0 {
			lc.Infof("Memory Profile - Last GC Pause: %.3f ms",
				float64(mem.PauseNs[(mem.NumGC+255)%256])/1000000)
		}

		time.Sleep(10 * time.Second)
	}
}

func StartPprofServ() {
	log.Println(http.ListenAndServe("localhost:6060", nil))
}

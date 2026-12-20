// Command rcmgr-probe prints the go-libp2p default resource-manager limits
// exactly as libp2p.New computes them in this environment.
package main

import (
	"fmt"

	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/pbnjay/memory"
)

func main() {
	limits := rcmgr.DefaultLimits
	limiter := rcmgr.NewFixedLimiter(limits.AutoScale())
	sys := limiter.GetSystemLimits()
	tr := limiter.GetTransientLimits()
	fmt.Printf("total_memory_bytes=%d\n", memory.TotalMemory())
	fmt.Printf("system:    InboundConns=%d OutboundConns=%d TotalConns=%d FD=%d\n",
		sys.GetConnLimit(1), sys.GetConnLimit(2), sys.GetConnTotalLimit(), sys.GetFDLimit())
	fmt.Printf("transient: InboundConns=%d OutboundConns=%d TotalConns=%d FD=%d\n",
		tr.GetConnLimit(1), tr.GetConnLimit(2), tr.GetConnTotalLimit(), tr.GetFDLimit())
}

// NextBoxService.exe: the NextBox service (see internal/service). It is
// installed and started by NextBox ("设置 → TUN 模式 → 服务模式"); run by hand,
// it only says so.
//
//	NextBoxService --describe    print its version and the protocol it speaks
//	                             (ui/package.sh compares them with NextBox's)
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"golang.org/x/sys/windows/svc"

	"nextbox/internal/service"
)

// Version is set by the build (-ldflags "-X main.Version=…") to NextBox's.
var Version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--describe" {
		b, _ := json.Marshal(service.Describe(Version))
		fmt.Println(string(b))
		return
	}
	if ok, err := svc.IsWindowsService(); err != nil || !ok {
		fmt.Fprintln(os.Stderr, "NextBoxService is the Windows service of NextBox; install it from NextBox (Settings → TUN mode).")
		os.Exit(2)
	}
	if err := service.Run(Version); err != nil {
		os.Exit(1)
	}
}

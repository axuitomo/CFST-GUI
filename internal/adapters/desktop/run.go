package desktop

import (
	"fmt"
	"os"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// Run starts the desktop GUI shell after enforcing removed-CLI and profiling guards.
func Run(args []string, resources host.Resources) {
	i18n.EnableSystemAutoDetection()
	stopProfile := host.StartCPUProfileFromEnv()
	defer stopProfile()

	host.SetResources(resources)
	if dropped := host.HandleRemovedCLI(args); len(dropped) > 0 {
		host.SetStartupDroppedSources(dropped)
	}
	if err := runGUI(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		stopProfile()
		os.Exit(1)
	}
}

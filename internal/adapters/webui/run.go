package webui

import (
	"context"
	"fmt"
	"os"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// Run starts WebUI mode (or executes --healthcheck) with shared host resources.
func Run(args []string, resources host.Resources) {
	i18n.EnableSystemAutoDetection()
	host.SetResources(resources)
	if shouldRunWebUIHealthcheck(args) {
		os.Exit(runWebUIHealthcheck(context.Background(), os.Getenv("CFST_WEBUI_ADDR"), webUIHealthcheckClient))
	}
	_ = host.HandleRemovedCLI(args)
	if err := runWebUI(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

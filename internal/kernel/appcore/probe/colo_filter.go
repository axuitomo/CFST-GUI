package probe

import "github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"

func ResolveConfiguredColos(paths colodict.Paths, raw string, label string) ([]string, error) {
	return colodict.ResolveConfiguredColos(paths, raw, label)
}

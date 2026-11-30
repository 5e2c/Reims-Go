package app

import (
	"fmt"

	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/macos/reims"
	rt "github.com/Nwflower/reims-go/internal/runtime"
)

func (a *App) client() (*reims.Client, error) {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(cfg)
	if err != nil {
		return nil, fmt.Errorf("%s", i18n.T(cfg.Locale, "err.runtime_not_installed"))
	}
	return reims.NewClient(cfg, *active), nil
}

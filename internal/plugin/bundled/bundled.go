// Package bundled embeds official L1 plugin packages shipped inside reims-go.exe
// (docs/plugin-architecture.md §5.4, §9). They exercise the exact same manifest
// parsing, permission checking, settings rendering, and enable/disable lifecycle
// as external packages, with trust=official and removable=false.
package bundled

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/version"
)

//go:embed wheel-invert/plugin.json
var bundledFS embed.FS

// WheelInvertPluginID is the ID of the bundled mouse-wheel inversion L1 plugin.
const WheelInvertPluginID = "reims.input.wheel-invert"

// BundledManifests returns all official bundled L1 plugin manifests embedded in
// the binary, with version aligned to the host application version.
func BundledManifests() ([]plugin.Manifest, error) {
	paths := []string{
		"wheel-invert/plugin.json",
	}
	out := make([]plugin.Manifest, 0, len(paths))
	appVer := strings.TrimPrefix(strings.TrimSpace(version.Version), "v")
	if appVer == "" || appVer == "dev" {
		appVer = "0.2.6"
	}
	for _, p := range paths {
		raw, err := bundledFS.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read bundled manifest %s: %w", p, err)
		}
		var m plugin.Manifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("parse bundled manifest %s: %w", p, err)
		}
		m.Version = appVer
		out = append(out, m)
	}
	return out, nil
}

package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/plugin/builtin"
	"github.com/Nwflower/reims-go/internal/plugin/bundled"
	"github.com/Nwflower/reims-go/internal/version"
)

func openCLIPluginManager(cfg *config.Config, safeMode bool) (*plugin.Manager, *driver.Router, error) {
	mgr, err := plugin.NewManager(plugin.ManagerOptions{
		DataRoot:    cfg.DataRoot,
		HostVersion: version.Version,
		SafeMode:    safeMode,
		RedactFn:    reims.RedactText,
		Logger: func(source, line string) {
			fmt.Fprintf(os.Stderr, "[%s] %s\n", source, line)
		},
		SidecarDriverFactory: func(contrib plugin.GuestDriverContribution, sup *plugin.SidecarSupervisor) any {
			return driver.NewSidecarDriver(contrib, sup)
		},
	})
	if err != nil {
		return nil, nil, err
	}
	cb := builtin.HostCallbacks{
		GetConfig: func() config.Config { return *cfg },
		Log: func(source, line string) {
			fmt.Fprintf(os.Stderr, "[%s] %s\n", source, line)
		},
	}
	router := driver.NewRouter(mgr.Registry(), func() string {
		return filepath.Join(cfg.XDGDataDir(), "reims-ctl", "vms")
	})
	mgr.Registry().SetInUseChecker(func(pluginID string) (bool, string, error) {
		if pluginID == builtin.IDDriverReimsMacOS {
			return router.CheckDriverInUse(context.Background(), builtin.IDDriverReimsMacOS)
		}
		seen := map[string]bool{}
		candidates := append([]string{pluginID}, mgr.Registry().DeclaredDriverIDs(pluginID)...)
		for _, did := range candidates {
			if did == "" || seen[did] {
				continue
			}
			seen[did] = true
			if inUse, reason, err := router.CheckDriverInUse(context.Background(), did); err != nil || inUse {
				return inUse, reason, err
			}
		}
		return false, "", nil
	})
	if err := builtin.RegisterAll(mgr.Registry(), cb, mgr.DesiredFor); err != nil {
		mgr.Close()
		return nil, nil, err
	}
	if list, err := bundled.BundledManifests(); err == nil {
		_ = mgr.LoadBundled(list)
	}
	_ = mgr.LoadExternal()
	mgr.Registry().Reconcile(context.Background())

	return mgr, router, nil
}

func cmdPlugin(cfg *config.Config, loc i18n.Locale, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: reims-go plugin <list|install|link|enable|disable|remove|info|doctor|run>")
	}
	ctx := context.Background()
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("plugin list", flag.ContinueOnError)
		asJSON := fs.Bool("json", false, "Output JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		list := mgr.Registry().List()
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(list)
		}
		for _, p := range list {
			mark := " "
			if p.State == plugin.StateActive {
				mark = "*"
			} else if p.State == plugin.StateDegraded || p.State == plugin.StateFailed {
				mark = "!"
			}
			fmt.Printf("%s %-34s %-8s %-8s %-9s %-8s %s\n",
				mark, p.ID, p.Version, p.Tier, p.Trust, p.State, p.Name.Get(string(loc)))
		}
		return nil

	case "install":
		if len(args) < 2 {
			return fmt.Errorf("usage: reims-go plugin install <archive.zip>")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		info, err := mgr.InstallLocalArchive(ctx, args[1], plugin.PackageInstallOptions{})
		if err != nil {
			return err
		}
		fmt.Println(i18n.T(loc, "plugin.installed", info.ID, info.Version, info.Trust, info.Tier))
		if info.NeedsApproval {
			fmt.Println(i18n.T(loc, "plugin.needs_approval", info.ID))
		}
		return nil

	case "link":
		if len(args) < 2 {
			return fmt.Errorf("usage: reims-go plugin link <dir>")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		info, err := mgr.LinkDev(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Println(i18n.T(loc, "plugin.linked", info.ID, info.Version, info.InstallDir))
		return nil

	case "enable":
		fs := flag.NewFlagSet("plugin enable", flag.ContinueOnError)
		approve := fs.Bool("approve-high-risk", false, "Explicitly approve high-risk permissions or community L3 execution")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() < 1 {
			return fmt.Errorf("usage: reims-go plugin enable [--approve-high-risk] <id>")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		if err := mgr.Enable(ctx, fs.Arg(0), *approve); err != nil {
			return err
		}
		fmt.Println(i18n.T(loc, "plugin.enabled", fs.Arg(0)))
		return nil

	case "disable":
		if len(args) < 2 {
			return fmt.Errorf("usage: reims-go plugin disable <id>")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		if err := mgr.Disable(ctx, args[1]); err != nil {
			return err
		}
		fmt.Println(i18n.T(loc, "plugin.disabled", args[1]))
		return nil

	case "remove":
		fs := flag.NewFlagSet("plugin remove", flag.ContinueOnError)
		purge := fs.Bool("purge", false, "Also delete plugin private data and logs")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: reims-go plugin remove [--purge] <id>")
		}
		mgr, _, err := openCLIPluginManager(cfg, true)
		if err != nil {
			return err
		}
		defer mgr.Close()
		if err := mgr.Remove(ctx, fs.Arg(0), *purge); err != nil {
			return err
		}
		fmt.Println(i18n.T(loc, "plugin.removed", fs.Arg(0), *purge))
		return nil

	case "info":
		if len(args) < 2 {
			return fmt.Errorf("usage: reims-go plugin info <id>")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		info, ok := mgr.Registry().Info(args[1])
		if !ok {
			return fmt.Errorf("%s", i18n.T(loc, "plugin.not_found", args[1]))
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(info)

	case "doctor":
		fs := flag.NewFlagSet("plugin doctor", flag.ContinueOnError)
		contractPath := fs.String("contract", "", "Optional path to ui-contract.json for CSS validation")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		var contract *plugin.UIContract
		if *contractPath != "" {
			raw, err := os.ReadFile(*contractPath)
			if err != nil {
				return err
			}
			var c plugin.UIContract
			if err := json.Unmarshal(raw, &c); err != nil {
				return fmt.Errorf("parse ui-contract.json: %w", err)
			}
			contract = &c
		}
		target := ""
		if fs.NArg() > 0 {
			target = fs.Arg(0)
		}
		// If target is an existing directory, validate it directly (developer workflow, §5.1).
		if target != "" {
			if st, err := os.Stat(target); err == nil && st.IsDir() {
				findings := plugin.DoctorDirectory(target, version.Version, contract)
				return printDoctorFindings(loc, findings)
			}
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		if target != "" {
			info, ok := mgr.Registry().Info(target)
			if !ok {
				return fmt.Errorf("%s", i18n.T(loc, "plugin.target_not_found", target))
			}
			if info.InstallDir == "" {
				fmt.Printf("[ok] %s@%s (%s, state=%s)\n", info.ID, info.Version, info.Source, info.State)
				return nil
			}
			return printDoctorFindings(loc, plugin.DoctorDirectory(info.InstallDir, version.Version, contract))
		}
		// Audit all installed external plugins.
		var allFindings []plugin.DoctorFinding
		for _, info := range mgr.Registry().List() {
			if info.InstallDir != "" {
				allFindings = append(allFindings, plugin.DoctorDirectory(info.InstallDir, version.Version, contract)...)
			} else {
				allFindings = append(allFindings, plugin.DoctorFinding{
					Severity: "ok",
					Check:    info.ID,
					Message:  fmt.Sprintf("%s@%s state=%s", info.ID, info.Version, info.State),
				})
			}
		}
		return printDoctorFindings(loc, allFindings)

	case "run":
		if len(args) < 3 {
			return fmt.Errorf("usage: reims-go plugin run <id> <command> [key=value...]")
		}
		mgr, _, err := openCLIPluginManager(cfg, false)
		if err != nil {
			return err
		}
		defer mgr.Close()
		cmdArgs := map[string]any{}
		for _, kv := range args[3:] {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || strings.TrimSpace(k) == "" {
				return fmt.Errorf("invalid argument %q (expected key=value)", kv)
			}
			cmdArgs[k] = v
		}
		res, err := mgr.Registry().InvokeCommand(ctx, args[1], args[2], cmdArgs)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)

	default:
		return fmt.Errorf("unknown plugin subcommand %q", args[0])
	}
}

func printDoctorFindings(loc i18n.Locale, findings []plugin.DoctorFinding) error {
	hasErr := false
	for _, f := range findings {
		fmt.Printf("[%s] (%s) %s\n", f.Severity, f.Check, f.Message)
		if f.Severity == "error" {
			hasErr = true
		}
	}
	if hasErr {
		return fmt.Errorf("%s", i18n.T(loc, "plugin.doctor.errors"))
	}
	return nil
}

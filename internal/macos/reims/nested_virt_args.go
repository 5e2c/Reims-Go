package reims

import "strings"

// NestedVirtTokens asks QEMU for VMX in the guest's CPU, so that macOS can run VMs of its own
// (Docker Desktop, UTM). reims-ctl adds `vmx=on` to `-cpu` only where KVM offers VMX
// (reims-vgpu 3731afd9 crates/reims-ctl/src/qemu.rs:310-315), never on Windows. QEMU registers
// a `-cpu` `name=value` flag as a global property of the CPU type (qemu-reims-vgpu 4571bc5
// target/i386/cpu.c:7952-7956) and applies every global property to each device it creates
// (qom/object.c:445-480), so `-global` on the x86-64 CPU type adds that one feature to any
// CPU model and every vCPU without restating the rest of `-cpu`. Whether the hypervisor then
// gives VMX shows only in the guest: on some PCs Windows refuses nested virtualization (see
// prepareWHPXFallback in the macOS driver), and the switch has no effect there.
var NestedVirtTokens = []string{"-global", "driver=x86_64-cpu,property=vmx,value=on"}

// StripNestedVirtArgs takes NestedVirtTokens out of a QEMU extra-args string and leaves the
// other arguments as they are.
func StripNestedVirtArgs(extraArgs string) string {
	tokens := splitShellTokens(extraArgs)
	kept := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		if tokens[i] == NestedVirtTokens[0] && i+1 < len(tokens) && tokens[i+1] == NestedVirtTokens[1] {
			i++
			continue
		}
		kept = append(kept, tokens[i])
	}
	return strings.Join(kept, " ")
}

// MergeNestedVirtArgs puts NestedVirtTokens at the end of a QEMU extra-args string, or takes
// them out. They then count as the VM's own arguments, so this is for starts that have no
// argument ledger (startprep.Prepare); with one, the macOS driver owns them.
func MergeNestedVirtArgs(extraArgs string, enabled bool) string {
	base := strings.TrimSpace(StripNestedVirtArgs(extraArgs))
	if !enabled {
		return base
	}
	return strings.TrimSpace(base + " " + strings.Join(NestedVirtTokens, " "))
}

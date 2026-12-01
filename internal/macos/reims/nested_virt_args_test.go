package reims

import (
	"slices"
	"strings"
	"testing"
)

func TestMergeNestedVirtArgs(t *testing.T) {
	// The user's arguments, one of them quoted around a path with a space.
	const user = "-cpu host -drive 'id=disk,file=D:/My VMs/disk.img'"
	on := user + " " + strings.Join(NestedVirtTokens, " ")
	for _, tc := range []struct {
		name    string
		in      string
		enabled bool
		want    string
	}{
		{"adds them after the VM's own arguments", user, true, on},
		{"adds nothing else", on, true, on},
		{"takes them out", on, false, user},
		{"leaves a VM without them as it is", user, false, user},
		{"empties a VM that had only them", strings.Join(NestedVirtTokens, " "), false, ""},
		{"fills an empty string", "", true, strings.Join(NestedVirtTokens, " ")},
	} {
		if got := MergeNestedVirtArgs(tc.in, tc.enabled); got != tc.want {
			t.Errorf("%s: MergeNestedVirtArgs(%q, %v) = %q, want %q", tc.name, tc.in, tc.enabled, got, tc.want)
		}
	}
}

func TestNestedVirtLeavesAHandWrittenCPUModelAlone(t *testing.T) {
	// What a user may have written by hand before the switch existed.
	const own = "-cpu host,kvm=on,check,vmx=on -global driver=x86_64-cpu,property=vmx,value=off"
	if got := StripNestedVirtArgs(own); got != own {
		t.Fatalf("StripNestedVirtArgs(%q) = %q", own, got)
	}
}

func TestNestedVirtIsNotAReimsCtlOption(t *testing.T) {
	yes := true
	args, err := BuildSetArgs(SetOpts{Name: "mac", NestedVirt: &yes})
	if err != nil || !slices.Equal(args, []string{"set", "mac"}) {
		t.Fatalf("BuildSetArgs = %q, %v", args, err)
	}
	if HasCtlSetChanges(SetOpts{Name: "mac", NestedVirt: &yes}) {
		t.Fatal("the switch alone would call reims-ctl set")
	}
}

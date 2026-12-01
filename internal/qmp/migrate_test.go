package qmp

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"
)

type mockQMPReq struct {
	Execute   string          `json:"execute"`
	Arguments json.RawMessage `json:"arguments"`
}

func startMockQMP(t *testing.T, handle func(req mockQMPReq) (reply map[string]any, closeAfter bool)) (string, func() []mockQMPReq) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock QMP: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var mu sync.Mutex
	var recorded []mockQMPReq
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(nc net.Conn) {
				defer nc.Close()
				_, _ = nc.Write([]byte(`{"QMP":{"version":{"qemu":{"major":9,"minor":2,"micro":0}},"capabilities":[]}}` + "\n"))
				sc := bufio.NewScanner(nc)
				for sc.Scan() {
					var req mockQMPReq
					if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
						return
					}
					if req.Execute == "qmp_capabilities" {
						_, _ = nc.Write([]byte(`{"return":{}}` + "\n"))
						continue
					}
					mu.Lock()
					recorded = append(recorded, req)
					mu.Unlock()
					reply, closeAfter := handle(req)
					if reply != nil {
						b, _ := json.Marshal(reply)
						_, _ = nc.Write(append(b, '\n'))
					}
					if closeAfter {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), func() []mockQMPReq {
		mu.Lock()
		defer mu.Unlock()
		return append([]mockQMPReq(nil), recorded...)
	}
}

func TestSuspendToFileHappyPath(t *testing.T) {
	polls := 0
	addr, cmds := startMockQMP(t, func(req mockQMPReq) (map[string]any, bool) {
		switch req.Execute {
		case "stop", "migrate-set-capabilities", "migrate-set-parameters", "migrate":
			return map[string]any{"return": map[string]any{}}, false
		case "query-status":
			return map[string]any{"return": map[string]any{"running": false, "status": "paused"}}, false
		case "query-migrate":
			polls++
			if polls == 1 {
				return map[string]any{"return": map[string]any{
					"status": "active",
					"ram":    map[string]any{"transferred": 1024, "remaining": 1024, "total": 2048},
				}}, false
			}
			return map[string]any{"return": map[string]any{
				"status":     "completed",
				"total-time": 4500,
				"ram":        map[string]any{"transferred": 2048, "remaining": 0, "total": 2048},
			}}, false
		case "quit":
			return map[string]any{"return": map[string]any{}}, true
		default:
			t.Errorf("unexpected QMP command: %s", req.Execute)
			return map[string]any{"return": map[string]any{}}, false
		}
	})

	c, err := Dial(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	var progress []MigrateProgress
	if err := suspendToFileConn(context.Background(), c, `C:\VMs\mac\suspend.vmstate`, func(p MigrateProgress) {
		progress = append(progress, p)
	}); err != nil {
		t.Fatalf("suspendToFileConn: %v", err)
	}
	if len(progress) != 2 || progress[1].Status != "completed" {
		t.Fatalf("unexpected progress: %+v", progress)
	}
	got := cmds()
	var names []string
	for _, r := range got {
		names = append(names, r.Execute)
	}
	want := "stop,query-status,migrate-set-capabilities,migrate-set-parameters,migrate,query-migrate,query-migrate,quit"
	if strings.Join(names, ",") != want {
		t.Fatalf("commands = %q, want %q", strings.Join(names, ","), want)
	}
}

func TestSuspendToFileFailureResumesPausedVM(t *testing.T) {
	addr, cmds := startMockQMP(t, func(req mockQMPReq) (map[string]any, bool) {
		switch req.Execute {
		case "stop", "migrate-set-capabilities", "migrate-set-parameters", "cont":
			return map[string]any{"return": map[string]any{}}, false
		case "query-status":
			return map[string]any{"return": map[string]any{"running": false, "status": "paused"}}, false
		case "migrate":
			return map[string]any{"error": map[string]any{"class": "GenericError", "desc": "disk full"}}, false
		default:
			return map[string]any{"return": map[string]any{}}, false
		}
	})

	c, err := Dial(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	err = suspendToFileConn(context.Background(), c, `C:\VMs\mac\suspend.vmstate`, nil)
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("expected disk full error, got %v", err)
	}
	var sawCont bool
	for _, r := range cmds() {
		if r.Execute == "cont" {
			sawCont = true
		}
		if r.Execute == "quit" {
			t.Fatal("must not quit QEMU when migrate fails")
		}
	}
	if !sawCont {
		t.Fatal("expected cont rollback when migrate fails while paused")
	}
}

func TestResumeFromFileHappyPath(t *testing.T) {
	addr, cmds := startMockQMP(t, func(req mockQMPReq) (map[string]any, bool) {
		switch req.Execute {
		case "migrate-set-capabilities", "migrate-set-parameters", "migrate-incoming", "cont":
			return map[string]any{"return": map[string]any{}}, false
		case "query-migrate":
			return map[string]any{"return": map[string]any{"status": "completed", "total-time": 1900}}, false
		default:
			t.Errorf("unexpected QMP command: %s", req.Execute)
			return map[string]any{"return": map[string]any{}}, false
		}
	})

	c, err := Dial(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	if err := resumeFromFileConn(context.Background(), c, `C:\VMs\mac\suspend.vmstate`, nil); err != nil {
		t.Fatalf("resumeFromFileConn: %v", err)
	}
	got := cmds()
	var names []string
	var sawExitOnErrorFalse bool
	for _, r := range got {
		names = append(names, r.Execute)
		if r.Execute == "migrate-incoming" && strings.Contains(string(r.Arguments), `"exit-on-error":false`) {
			sawExitOnErrorFalse = true
		}
	}
	want := "migrate-set-capabilities,migrate-set-parameters,migrate-incoming,query-migrate,cont"
	if strings.Join(names, ",") != want {
		t.Fatalf("commands = %q, want %q", strings.Join(names, ","), want)
	}
	if !sawExitOnErrorFalse {
		t.Fatal("expected migrate-incoming to pass exit-on-error:false")
	}
}

func TestResumeFromFileFailedDoesNotCont(t *testing.T) {
	addr, cmds := startMockQMP(t, func(req mockQMPReq) (map[string]any, bool) {
		switch req.Execute {
		case "migrate-set-capabilities", "migrate-set-parameters", "migrate-incoming":
			return map[string]any{"return": map[string]any{}}, false
		case "query-migrate":
			return map[string]any{"return": map[string]any{"status": "failed", "error-desc": "corrupt RVGSNAP1 snapshot"}}, false
		default:
			return map[string]any{"return": map[string]any{}}, false
		}
	})

	c, err := Dial(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	err = resumeFromFileConn(context.Background(), c, `C:\VMs\mac\suspend.vmstate`, nil)
	if err == nil || !strings.Contains(err.Error(), "corrupt RVGSNAP1 snapshot") {
		t.Fatalf("expected corrupt snapshot error, got %v", err)
	}
	for _, r := range cmds() {
		if r.Execute == "cont" {
			t.Fatal("must not issue cont when restore failed")
		}
	}
}

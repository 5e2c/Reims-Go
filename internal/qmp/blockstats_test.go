package qmp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestQueryAndBlockStatsAgainstMockQMP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	type capturedReq struct {
		Execute   string         `json:"execute"`
		Arguments map[string]any `json:"arguments"`
	}
	reqsCh := make(chan []capturedReq, 1)

	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		fmt.Fprint(c, `{"QMP":{"version":{"qemu":{"major":11,"minor":1,"micro":90}}}}`+"\r\n")
		sc := bufio.NewScanner(c)
		var reqs []capturedReq
		for sc.Scan() {
			var req capturedReq
			_ = json.Unmarshal(sc.Bytes(), &req)
			reqs = append(reqs, req)
			switch req.Execute {
			case "qmp_capabilities", "block-latency-histogram-set":
				fmt.Fprint(c, `{"return":{}}`+"\r\n")
			case "query-blockstats":
				// Interleave an async event before the actual reply.
				fmt.Fprint(c, `{"event":"RTC_CHANGE","data":{"offset":0}}`+"\r\n")
				fmt.Fprint(c, `{"return":[{"device":"disk","node-name":"#block123","stats":{"rd_bytes":4096,"wr_bytes":8192,"rd_operations":1,"wr_operations":2,"flush_operations":3,"rd_total_time_ns":150000,"wr_total_time_ns":300000,"flush_total_time_ns":900000,"flush_latency_histogram":{"boundaries":[100000,1000000],"bins":[1,2,0]}},"parent":{"node-name":"#file456","stats":{"rd_bytes":4096,"wr_bytes":16384,"rd_operations":1,"wr_operations":4,"flush_operations":3,"rd_total_time_ns":100000,"wr_total_time_ns":200000,"flush_total_time_ns":850000}}}]}`+"\r\n")
			default:
				fmt.Fprint(c, `{"error":{"class":"CommandNotFound","desc":"unknown"}}`+"\r\n")
			}
		}
		reqsCh <- reqs
	}()

	q, err := Dial(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()

	if err := q.SetBlockLatencyHistogram("disk", []uint64{100_000, 1_000_000}); err != nil {
		t.Fatalf("SetBlockLatencyHistogram: %v", err)
	}
	entries, err := q.QueryBlockStats()
	if err != nil {
		t.Fatalf("QueryBlockStats: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}
	disk, ok := FindBlockStats(entries, "disk")
	if !ok {
		t.Fatal("FindBlockStats(disk) not found")
	}
	if disk.Stats.FlushOperations != 3 || disk.Stats.FlushTotalTimeNS != 900000 {
		t.Fatalf("unexpected flush stats: %+v", disk.Stats)
	}
	if disk.Stats.FlushLatencyHistogram == nil || len(disk.Stats.FlushLatencyHistogram.Bins) != 3 || disk.Stats.FlushLatencyHistogram.Bins[1] != 2 {
		t.Fatalf("unexpected flush histogram: %+v", disk.Stats.FlushLatencyHistogram)
	}
	if disk.Parent == nil || disk.Parent.Stats.WrBytes != 16384 {
		t.Fatalf("unexpected parent stats: %+v", disk.Parent)
	}

	// Clearing histogram sends only id without boundaries.
	if err := q.SetBlockLatencyHistogram("disk", nil); err != nil {
		t.Fatalf("clear histogram: %v", err)
	}
	if err := q.SetBlockLatencyHistogram("", nil); err == nil {
		t.Fatal("expected error for empty device id")
	}
	if _, err := q.Query("nonexistent", nil); err == nil || !strings.Contains(err.Error(), "CommandNotFound") {
		t.Fatalf("expected CommandNotFound, got %v", err)
	}

	q.Close()
	reqs := <-reqsCh
	if len(reqs) != 5 {
		t.Fatalf("server saw %d requests, want 5: %+v", len(reqs), reqs)
	}
	if _, hasBoundaries := reqs[1].Arguments["boundaries"]; !hasBoundaries {
		t.Fatalf("set histogram missing boundaries: %+v", reqs[1].Arguments)
	}
	if _, hasBoundaries := reqs[3].Arguments["boundaries"]; hasBoundaries {
		t.Fatalf("clear histogram should omit boundaries: %+v", reqs[3].Arguments)
	}
}

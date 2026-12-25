package agent

import (
	"context"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/pb"
)

func TestHasStartingProxies(t *testing.T) {
	str := func(v string) *string { return &v }
	tests := []struct {
		name    string
		runtime *pb.FRPClientRuntimeInfo
		want    bool
	}{
		{name: "nil runtime", runtime: nil, want: false},
		{name: "stopped runtime", runtime: &pb.FRPClientRuntimeInfo{
			Running: false,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("new")}},
		}, want: false},
		{name: "empty status without err", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("")}},
		}, want: true},
		{name: "new status without err", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("new")}},
		}, want: true},
		{name: "wait start status without err", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("wait start")}},
		}, want: true},
		{name: "starting status with err ignored", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("wait start"), Err: str("bind failed")}},
		}, want: false},
		{name: "running status", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{{Name: str("p1"), Status: str("running")}},
		}, want: false},
		{name: "mixed running and starting", runtime: &pb.FRPClientRuntimeInfo{
			Running: true,
			Proxies: []*pb.ProxyWorkingStatus{
				{Name: str("p1"), Status: str("running")},
				{Name: str("p2"), Status: str("new")},
			},
		}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasStartingProxies(tt.runtime); got != tt.want {
				t.Fatalf("hasStartingProxies() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScheduleDelayedReportFiresAndDeduplicates(t *testing.T) {
	c := &agentControllerImpl{
		pendingReports: make(chan struct{}, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.scheduleDelayedReport(ctx, 25*time.Millisecond)
	c.scheduleDelayedReport(ctx, 25*time.Millisecond)

	select {
	case <-c.pendingReports:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected delayed report signal")
	}

	select {
	case <-c.pendingReports:
		t.Fatal("expected duplicate schedule to be deduplicated")
	case <-time.After(60 * time.Millisecond):
	}
}

func TestScheduleDelayedReportRespectsCancel(t *testing.T) {
	c := &agentControllerImpl{
		pendingReports: make(chan struct{}, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.scheduleDelayedReport(ctx, 40*time.Millisecond)
	cancel()

	select {
	case <-c.pendingReports:
		t.Fatal("expected canceled delayed report not to fire")
	case <-time.After(100 * time.Millisecond):
	}

	// After cancel clears the guard, a new active context can schedule again.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	c.scheduleDelayedReport(ctx2, 20*time.Millisecond)
	select {
	case <-c.pendingReports:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected subsequent delayed report to fire")
	}
}

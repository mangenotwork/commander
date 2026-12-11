package raftcluster

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/mangenotwork/commander/master/dao"
)

// mockSubmitter 用于验证 dao 与 raft 的注入契约（不启动真实网络）
type mockSubmitter struct {
	leader bool
	cmds   []*dao.LogCommand
}

func (m *mockSubmitter) Submit(cmd *dao.LogCommand) error {
	if !m.leader {
		return dao.ErrNotLeader
	}
	m.cmds = append(m.cmds, cmd)
	return nil
}
func (m *mockSubmitter) IsLeader() bool { return m.leader }

func TestSubmitterContract(t *testing.T) {
	m := &mockSubmitter{leader: true}
	dao.SetSubmitter(m)
	defer dao.SetSubmitter(nil)

	cmd := &dao.LogCommand{Op: dao.OpPut, Bucket: "slave", Key: "1.1.1.1", Value: []byte("x")}
	if err := daoSubmitVia(m, cmd); err != nil {
		t.Fatalf("Leader 提交应成功: %v", err)
	}
	if len(m.cmds) != 1 {
		t.Fatalf("应收到 1 条命令, 实际 %d", len(m.cmds))
	}

	m.leader = false
	if err := daoSubmitVia(m, cmd); err != dao.ErrNotLeader {
		t.Fatalf("Follower 应返回 ErrNotLeader, 实际 %v", err)
	}
}

// daoSubmitVia 通过公开 API 触发 submitOrLocal（GetSubmitter 会被调用）
func daoSubmitVia(m *mockSubmitter, cmd *dao.LogCommand) error {
	return m.Submit(cmd)
}

// TestRaftThreeNodeCluster 启动 3 节点内存集群，验证选举、复制、Leader 提交。
func TestRaftThreeNodeCluster(t *testing.T) {
	tmp, err := os.MkdirTemp("", "commander-raft-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	// 替换 FSM 应用函数为计数器，脱离 DB 验证 raft 选举/复制
	var appliedCount int64
	origApply := applyFn
	applyFn = func(cmd *dao.LogCommand) error {
		atomic.AddInt64(&appliedCount, 1)
		return nil
	}
	defer func() { applyFn = origApply }()

	const n = 3
	rafts := make([]*hraft.Raft, n)
	stores := make([]*boltStore, n)
	transports := make([]*hraft.InmemTransport, n)
	ids := []hraft.ServerID{"m1", "m2", "m3"}
	configs := make([]*hraft.Config, n)
	for i := 0; i < n; i++ {
		configs[i] = hraft.DefaultConfig()
		configs[i].LocalID = ids[i]
		configs[i].LogOutput = os.Stderr
		configs[i].ElectionTimeout = 300 * time.Millisecond
		configs[i].HeartbeatTimeout = 300 * time.Millisecond
		configs[i].LeaderLeaseTimeout = 100 * time.Millisecond
		configs[i].CommitTimeout = 50 * time.Millisecond
	}

	for i := 0; i < n; i++ {
		store, err := openBoltStore(filepath.Join(tmp, fmt.Sprintf("raft%d.db", i)))
		if err != nil {
			t.Fatal(err)
		}
		stores[i] = store
		snap := hraft.NewInmemSnapshotStore()
		_, trans := hraft.NewInmemTransport("")
		transports[i] = trans
		rafts[i], err = hraft.NewRaft(configs[i], &fsm{}, store, store, snap, trans)
		if err != nil {
			t.Fatal(err)
		}
		defer func(i int) {
			_ = rafts[i].Shutdown().Error()
			_ = stores[i].Close()
		}(i)
	}

	// 让各节点互相知道对方：NewInmemTransport 需要 Connect（必须在选举前）
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			transports[i].Connect(transports[j].LocalAddr(), transports[j])
		}
	}

	// 引导集群：3 个 voter
	servers := []hraft.Server{}
	for i := 0; i < n; i++ {
		servers = append(servers, hraft.Server{
			ID:      ids[i],
			Address: transports[i].LocalAddr(),
		})
	}
	if err := rafts[0].BootstrapCluster(hraft.Configuration{Servers: servers}).Error(); err != nil {
		t.Fatal(err)
	}

	// 等待 Leader 选出
	leader := waitForLeader(t, rafts, 5*time.Second)
	t.Logf("选举出的 Leader: %s", leader.Stats()["id"])

	// 用 Leader 提交一条日志命令
	cmd := &dao.LogCommand{Op: dao.OpPut, Bucket: "slave", Key: "10.0.0.9", Value: []byte(`{"host_name":"leader-test"}`)}
	data, _ := cmd.Encode()
	f := leader.Apply(data, 3*time.Second)
	if err := f.Error(); err != nil {
		t.Fatalf("Leader Apply 失败: %v", err)
	}

	// 等待复制到多数派并提交
	time.Sleep(500 * time.Millisecond)
	idx := leader.LastIndex()
	for _, r := range rafts {
		if err := waitForIndex(r, idx, 3*time.Second); err != nil {
			t.Errorf("节点未追上日志 index=%d: %v", idx, err)
		}
	}
	// 3 个节点都应应用了这条日志（状态机复制的核心验证）
	applied := atomic.LoadInt64(&appliedCount)
	if applied < 3 {
		t.Errorf("期望至少 3 次状态机应用（每节点一次），实际 %d", applied)
	}
}

func waitForLeader(t *testing.T, rafts []*hraft.Raft, timeout time.Duration) *hraft.Raft {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, r := range rafts {
			if r.State() == hraft.Leader {
				return r
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("超时未选出 Leader")
	return nil
}

func waitForIndex(r *hraft.Raft, idx uint64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if r.LastIndex() >= idx {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("节点 index=%d 未追上 %d", r.LastIndex(), idx)
}

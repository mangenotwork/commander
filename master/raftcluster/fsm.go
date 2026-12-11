package raftcluster

import (
	"io"

	"github.com/hashicorp/raft"

	"github.com/mangenotwork/commander/master/dao"
)

// applyFn 是 FSM 实际执行写命令的函数。默认走 dao.ApplyCommand；
// 测试时可替换为计数函数，以便脱离 DB 验证 raft 选举与复制机制。
var applyFn = func(cmd *dao.LogCommand) error { return dao.ApplyCommand(cmd) }

// fsm 实现 raft.FSM：把已提交的日志命令应用到本地 BoltDB。
// 这是"状态机复制"的核心——Leader 与 Follower 执行完全相同的命令序列，
// 因此本地状态机最终一致。
type fsm struct{}

func (f *fsm) Apply(log *raft.Log) interface{} {
	cmd, err := dao.DecodeCommand(log.Data)
	if err != nil {
		return err
	}
	if err := applyFn(cmd); err != nil {
		return err
	}
	return nil
}

// Snapshot 返回当前状态机快照的句柄。真正的 IO 在 Persist 中完成。
func (f *fsm) Snapshot() (raft.FSMSnapshot, error) {
	return &fsmSnapshot{}, nil
}

// Restore 从快照恢复状态机：用快照字节覆盖 data.db。
func (f *fsm) Restore(rc io.ReadCloser) error {
	defer rc.Close()
	return dao.RestoreFrom(rc)
}

// fsmSnapshot 把 BoltDB 的一致性快照写入 raft 的 sink。
type fsmSnapshot struct{}

func (s *fsmSnapshot) Persist(sink raft.SnapshotSink) error {
	err := dao.WriteSnapshotTo(sink)
	if err != nil {
		_ = sink.Cancel()
		return err
	}
	return sink.Close()
}

func (s *fsmSnapshot) Release() {}

package dao

import (
	"errors"

	"sync"
)

// ErrNotLeader 表示当前节点不是 Leader，写操作应被拒绝并由客户端重定向到 Leader。
var ErrNotLeader = errors.New("当前 master 不是 Leader，写操作被拒绝")

// Submitter 由 raftcluster.Cluster 实现。dao 包不依赖 raft 包，
// 通过接口注入避免循环依赖。
type Submitter interface {
	Submit(cmd *LogCommand) error
	IsLeader() bool
}

var (
	submitterMu sync.RWMutex
	submitter   Submitter
)

// SetSubmitter 注入 raft 提交器。main 在 raft.Init 成功后调用。
// 传 nil 表示单机模式（写操作直接落本地库）。
func SetSubmitter(s Submitter) {
	submitterMu.Lock()
	submitter = s
	submitterMu.Unlock()
}

// GetSubmitter 返回当前提交器（可能为 nil）
func GetSubmitter() Submitter {
	submitterMu.RLock()
	defer submitterMu.RUnlock()
	return submitter
}

// submitOrLocal 统一写入入口：集群模式走 raft，单机模式直接落库。
// dao 的所有写操作都应通过它，确保"要么全走 raft，要么全走本地"的一致性。
func submitOrLocal(cmd *LogCommand) error {
	s := GetSubmitter()
	if s == nil {
		return ApplyCommand(cmd)
	}
	return s.Submit(cmd)
}

// CanWriteLocal 判断当前节点是否允许发起写操作。
// 单机模式恒为 true；集群模式下仅 Leader 可写。
// 定时任务（cron）等后台工作在 Follower 上应跳过写，避免 ErrNotLeader 刷屏。
func CanWriteLocal() bool {
	s := GetSubmitter()
	return s == nil || s.IsLeader()
}

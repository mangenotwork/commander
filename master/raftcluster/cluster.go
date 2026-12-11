package raftcluster

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/raft"

	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/master/dao"
)

// Config Raft 集群配置（对应 configs.yaml 的 raft 段，由 main 转换注入）
type Config struct {
	Enabled           bool     // 是否启用集群模式
	NodeID            string   // 本节点 ID，集群内唯一
	BindAddr          string   // raft 传输监听地址 host:port（如 0.0.0.0:8300）
	Advertise         string   // 对外通告地址 host:port（默认等于 BindAddr）
	Peers             []string // 初始集群节点 ID 列表（仅首次 bootstrap 用）
	RaftDir           string   // raft 数据与快照目录
	LeaderHTTP        string   // 本节点 HTTP 地址 host:port，供 Follower 重定向用
	Bootstrap         bool     // 是否首次引导集群
	SnapshotThreshold uint64   // 触发快照的日志条数，默认 8192
}

// Cluster 封装 raft 实例与运行时状态。
type Cluster struct {
	raft       *raft.Raft
	store      *boltStore
	transport  *raft.NetworkTransport
	mu         sync.RWMutex
	leaderHTTP map[string]string // nodeID -> HTTP 地址，用于重定向
	cfg        Config
}

var (
	globalCluster *Cluster
	clusterMu     sync.RWMutex
)

// Init 初始化并启动 raft 节点。必须在 dao.DBInit 之后、UDP/HTTP 服务启动之前调用。
func Init(cfg Config) (*Cluster, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if cfg.NodeID == "" {
		return nil, fmt.Errorf("raft.nodeId 不能为空")
	}
	if cfg.BindAddr == "" {
		return nil, fmt.Errorf("raft.bindAddr 不能为空")
	}
	if cfg.Advertise == "" {
		cfg.Advertise = cfg.BindAddr
	}
	if cfg.SnapshotThreshold == 0 {
		cfg.SnapshotThreshold = 8192
	}
	if err := os.MkdirAll(cfg.RaftDir, 0700); err != nil {
		return nil, fmt.Errorf("创建 raft 目录失败: %w", err)
	}

	// 1) 存储层
	store, err := openBoltStore(filepath.Join(cfg.RaftDir, "raft.db"))
	if err != nil {
		return nil, err
	}

	// 2) 快照存储
	snapStore, err := raft.NewFileSnapshotStore(cfg.RaftDir, 2, os.Stderr)
	if err != nil {
		return nil, fmt.Errorf("创建快照存储失败: %w", err)
	}

	// 3) 传输层（TCP）
	addr, err := net.ResolveTCPAddr("tcp", cfg.BindAddr)
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("解析 bindAddr 失败: %w", err)
	}
	transport, err := raft.NewTCPTransport(cfg.BindAddr, addr, 3, 10*time.Second, os.Stderr)
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("创建 raft 传输失败: %w", err)
	}

	// 4) 构造 raft 节点
	config := raft.DefaultConfig()
	config.LocalID = raft.ServerID(cfg.NodeID)
	config.LogOutput = os.Stderr
	config.SnapshotThreshold = cfg.SnapshotThreshold

	r, err := raft.NewRaft(config, &fsm{}, store, store, snapStore, transport)
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("创建 raft 实例失败: %w", err)
	}

	c := &Cluster{
		raft:       r,
		store:      store,
		transport:  transport,
		leaderHTTP: make(map[string]string),
		cfg:        cfg,
	}
	c.leaderHTTP[cfg.NodeID] = cfg.LeaderHTTP

	// 5) 引导或加入集群
	if cfg.Bootstrap {
		servers := make([]raft.Server, 0, len(cfg.Peers))
		for _, p := range cfg.Peers {
			id, httpAddr := parsePeer(p)
			servers = append(servers, raft.Server{
				ID:       raft.ServerID(id),
				Address:  raft.ServerAddress(raftAddrByID(cfg, id)),
				Suffrage: raft.Voter,
			})
			if httpAddr != "" {
				c.leaderHTTP[id] = httpAddr
			}
		}
		if len(servers) == 0 {
			servers = []raft.Server{{ID: config.LocalID, Address: raft.ServerAddress(cfg.Advertise), Suffrage: raft.Voter}}
		}
		if err := r.BootstrapCluster(raft.Configuration{Servers: servers}).Error(); err != nil {
			logger.Warn("BootstrapCluster: ", err) // 已 bootstrap 过会报错，可忽略
		}
	}

	clusterMu.Lock()
	globalCluster = c
	clusterMu.Unlock()
	logger.Info("Raft 节点已启动 nodeID=", cfg.NodeID, " bind=", cfg.BindAddr, " leaderHTTP=", cfg.LeaderHTTP)
	return c, nil
}

// parsePeer 解析 peer 配置，支持 "id" 或 "id@host:port"（http 重定向地址）
func parsePeer(s string) (id, httpAddr string) {
	if i := strings.Index(s, "@"); i > 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// raftAddrByID 从 peers 中找出节点 id 对应的 raft 地址。
// 配置格式为 "id/raftAddr@httpAddr"，如 "m1/10.0.0.1:8300@10.0.0.1:18888"
func raftAddrByID(cfg Config, id string) string {
	for _, p := range cfg.Peers {
		pid, rest := parsePeer(p)
		if pid != id {
			continue
		}
		if i := strings.Index(rest, "@"); i > 0 {
			return rest[:i]
		}
		// 没有 @ 时 rest 本身可能就是 raftAddr
		if strings.Contains(rest, ":") {
			return rest
		}
	}
	return ""
}

// Submit 提交一条写命令到 Raft。仅 Leader 可提交；Follower 返回 ErrNotLeader。
// 命令经多数派提交后由 FSM.Apply 应用到本地状态机，本函数等待该过程完成。
func (c *Cluster) Submit(cmd *dao.LogCommand) error {
	if c == nil || c.raft == nil {
		return fmt.Errorf("raft 未初始化")
	}
	if c.raft.State() != raft.Leader {
		return dao.ErrNotLeader
	}
	data, err := cmd.Encode()
	if err != nil {
		return err
	}
	f := c.raft.Apply(data, 5*time.Second)
	if err := f.Error(); err != nil {
		return err
	}
	if resp := f.Response(); resp != nil {
		if e, ok := resp.(error); ok {
			return e
		}
	}
	return nil
}

// IsLeader 本节点是否为 Leader
func (c *Cluster) IsLeader() bool {
	return c != nil && c.raft != nil && c.raft.State() == raft.Leader
}

// LeaderHTTPAddr 返回当前 Leader 的 HTTP 地址（供 Web 重定向）。
func (c *Cluster) LeaderHTTPAddr() string {
	if c == nil || c.raft == nil {
		return ""
	}
	addr := string(c.raft.Leader())
	if addr == "" {
		return ""
	}
	// raft 地址是 host:raftPort，需要映射到该节点的 HTTP 地址
	c.mu.RLock()
	defer c.mu.RUnlock()
	for id, http := range c.leaderHTTP {
		// 通过 peer 配置中记录的 raftAddr 反查
		if raftAddrByID(c.cfg, id) == addr {
			return http
		}
	}
	// 未找到映射时，若自己就是 leader 返回自己的 HTTP 地址
	if c.IsLeader() {
		return c.cfg.LeaderHTTP
	}
	return ""
}

// Stats 返回 raft 统计信息（用于 /raft/status 接口）
func (c *Cluster) Stats() map[string]string {
	if c == nil || c.raft == nil {
		return map[string]string{"enabled": "false"}
	}
	s := c.raft.Stats()
	s["enabled"] = "true"
	s["state"] = c.raft.State().String()
	s["leader"] = string(c.raft.Leader())
	return s
}

// Shutdown 优雅关闭 raft 节点
func (c *Cluster) Shutdown() error {
	if c == nil || c.raft == nil {
		return nil
	}
	f := c.raft.Shutdown()
	if err := f.Error(); err != nil {
		return err
	}
	return c.store.Close()
}

// Global 返回全局集群实例
func Global() *Cluster {
	clusterMu.RLock()
	defer clusterMu.RUnlock()
	return globalCluster
}

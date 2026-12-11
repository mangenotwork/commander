# master 集群部署（Raft）

## 架构概览

- **Raft 状态机复制**：所有持久化写操作（slave 信息 / project / gateway / user / 告警 / 审计 / 性能数据）先经 Raft 日志复制到多数派，再由各节点的 FSM 应用到本地 BoltDB。读操作直接读本地状态机。
- **Leader 唯一写**：只有 Leader 接受写；Follower 的 Web 请求 307 重定向到 Leader，Follower 的后台定时任务自动跳过。
- **slave 只连 Leader**：slave 配置一个 VIP（或四层负载均衡），由运维保证 VIP 始终指向当前 Leader。slave 侧无需任何改动。
- **在线状态自愈**：slave 在线表（AllUdpClient）是内存态，不入 Raft。Leader 切换后，slave 的心跳发到新 Leader，约 15~30 秒内自动重建在线列表。

## 依赖与兼容

- `github.com/hashicorp/raft v1.3.9`（Go 1.12+，与本项目 go 1.16 兼容）
- Raft 日志/稳定存储：独立 BoltDB 文件 `<raftDir>/raft.db`
- 快照：`<raftDir>` 目录下，保留最近 2 份

## 配置（每节点一份 configs.yaml）

三节点示例，假设：`m1=10.0.40.201`、`m2=10.0.40.202`、`m3=10.0.40.203`。

**m1（首次引导节点）**：
```yaml
raft:
  enable: true
  nodeId: "m1"
  bindAddr: "0.0.0.0:8300"
  advertise: "10.0.40.201:8300"
  peers:
    - "m1/10.0.40.201:8300@10.0.40.201:18888"
    - "m2/10.0.40.202:8300@10.0.40.202:18888"
    - "m3/10.0.40.203:8300@10.0.40.203:18888"
  raftDir: "/data/raft"
  leaderHttp: "10.0.40.201:18888"
  bootstrap: true
  snapshotThreshold: 8192
```

**m2 / m3**：与 m1 相同，只改 4 处：
- `nodeId`: `m2` / `m3`
- `advertise`: 对应本机 IP:8300
- `leaderHttp`: 对应本机 IP:18888
- `bootstrap: false`

> peers 三节点必须完全一致。`id/raftAddr@httpAddr` 格式：raftAddr 用于节点间通讯，httpAddr 用于 Follower 重定向。

## 启动顺序

1. 三个节点配置好 crypto（口令一致，如 `commander`）和 raft 段。
2. **先启动 m1**（bootstrap=true），等待它选出自己为 Leader。
3. 再启动 m2、m3，它们会通过 peers 找到 m1 并加入集群。
4. 配置 VIP（如 `10.0.40.200`）指向三节点的 18888/16666；运维用 keepalived 或云负载均衡做健康检查，确保 VIP 始终指向 Leader。
5. slave 的 `configs.yaml` 中 `master.host` 指向 VIP。

## 验证

```bash
# 查看各节点 raft 状态（任意节点可访问，不重定向）
curl http://<节点IP>:18888/raft/status
# 返回中 state=Leader 或 Follower，leader=<Leader 的 raft 地址>

# 在 Follower 上访问管理页，应 307 重定向到 Leader
curl -i http://<Follower IP>:18888/home
# 期望：HTTP/1.1 307  Location: http://<Leader HTTP>/home

# 写一条数据后，检查各节点本地 DB 是否一致（选做，需进容器）
```

## 故障与恢复

- **Leader 宕机**：集群在约 1 秒内自动选出新 Leader；运维需把 VIP 切到新 Leader（健康检查会自动完成）。slave 心跳在新 Leader 重建在线状态。
- **Follower 宕机**：不影响服务；恢复后自动从 Leader 追赶日志。落后太多时会触发快照同步。
- **脑裂**：Raft 保证多数派才提交，少数派节点无 Leader 时 Web 返回 503，不会产生脏写。
- **回滚到单机**：把 `raft.enable` 改为 false，重启。注意：各节点本地 DB 可能有短暂差异，回滚前应在 Leader 上做一次数据备份。

## 已知限制

- **性能数据的复制开销**：performance.db 的心跳数据（每 5 秒/slave）也走 Raft，slave 数量大时会增加复制压力和日志量。若不需要性能数据高可用，可在后续版本加开关让 performance 保持本地。
- **WebSocket 不重定向**：在线终端、容器日志等 WS 连接（`Router.Any("/ws/...")`）未挂 LeaderRedirect。若从 Follower 打开这些页面，页面本身会重定向，但直连 WS 地址需自行指向 Leader。
- **快照不含 performance.db**：快照只序列化 data.db（业务状态机），performance 数据靠日志追赶。

## 代码结构

```
master/dao/
  raft_cmd.go        # LogCommand 定义 + ApplyCommand（local* 落库，FSM 唯一入口）
  raft_submit.go     # Submitter 接口 + submitOrLocal（写分发）+ CanWriteLocal
  raft_snapshot.go   # 快照序列化/恢复
master/raftcluster/
  store.go           # 基于 boltdb 的 LogStore + StableStore
  fsm.go             # raft.FSM：Apply/Snapshot/Restore
  cluster.go         # 节点初始化、Leader 判定、Submit、重定向地址、Stats
master/routers/
  base.go            # LeaderRedirect 中间件
  v1.go              # /raft/status 接口
```

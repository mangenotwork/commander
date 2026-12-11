package protocol

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// 本文件实现 master <-> slave UDP 通道的 v2 加密包格式（AES-256-GCM）。
//
// 设计目标：
//   - 机密性：Data 段用 AES-256-GCM 加密，抓包看不到明文。
//   - 完整性/认证：明文头（魔数+KeyID+时间戳+nonce+Cmd+CtxId）作为 GCM 的 AAD，
//     任何篡改（含命令码、上下文 ID）都会导致认证失败。
//   - 防重放：时间戳窗口 + nonce 去重；惰性清理，无常驻 goroutine。
//   - 灰度：off / relaxed / strict 三态，relaxed 同时接受 v1 与 v2。
//   - 零调用点改动：Packet / DecryptPacket 对外签名保持不变，内部按模式分流；
//     接收侧新增 OpenPacket 做完整校验，仅两个调用点需要替换。
//
// v2 包格式（共 headerV2Len + len(ciphertext) 字节，大端序）：
//
//	[0:4]    magic = 0xC0 0x4D 0x44 0x02 ("CMD" + version 2)
//	[4:20]   KeyID 16B    —— 身份标识（slave 填自己的 slaveId），参与 AAD
//	[20:28]  Timestamp 8B —— UnixNano，参与 AAD
//	[28:40]  Nonce 12B    —— GCM 标准 nonce，参与 AAD
//	[40:41]  Command 1B   —— 明文，供路由使用，参与 AAD
//	[41:57]  CtxId 16B    —— 明文，供事务匹配，参与 AAD
//	[57:]    Ciphertext   —— AES-256-GCM(Data)，含 16B tag
//
// 注意：v1 包前 16 字节是 ASCII 十六进制签名字串（'0'-'9','a'-'f'），
// 首字节不可能是 0xC0，因此 magic 可无歧义区分 v1/v2。

const (
	magicV2           uint32 = 0xC04D4402
	headerV2Len              = 57
	keyIDLen                 = 16
	nonceLen                 = 12
	defaultTimeWindow        = 60 * time.Second
	maxReplayEntries         = 200000
	kdfInfo                  = "commander/udp/v2"
)

var (
	ErrPacketTooShort  = errors.New("udp 包长度不足")
	ErrPlaintextPacket = errors.New("strict 模式拒绝明文(v1)包")
	ErrStalePacket     = errors.New("包时间戳超出允许窗口")
	ErrAuthFailed      = errors.New("GCM 认证失败：密钥错误或数据被篡改")
	ErrReplayPacket    = errors.New("重放包：nonce 重复")
	ErrReplayOverflow  = errors.New("防重放缓存已满")
)

// CryptoMode 加密模式
type CryptoMode string

const (
	ModeOff     CryptoMode = "off"     // 全明文，向后兼容，用于回滚
	ModeRelaxed CryptoMode = "relaxed" // 发 v2，收 v1+v2，灰度过渡
	ModeStrict  CryptoMode = "strict"  // 只收发 v2，拒绝明文
)

// CryptoConfig 加密配置，由 configs.yaml 的 crypto 段填充。
// Secret 支持 ${ENV_NAME} 语法从环境变量读取，避免密钥入库/入配置文件。
type CryptoConfig struct {
	Enable     bool
	Mode       CryptoMode
	Secret     string
	SlaveID    string
	TimeWindow int // 秒，<=0 使用默认 60
}

// runtimeCrypto 运行时全局状态。配置仅在启动时写入一次，之后只读，
// 因此 Packet/OpenPacket 的高并发调用只需 RLock。
type runtimeCrypto struct {
	mu         sync.RWMutex
	ready      bool
	workKey    []byte
	mode       CryptoMode
	localKeyID [keyIDLen]byte
	timeWindow time.Duration
	replay     *replayGuard
}

var cryptoRT runtimeCrypto

// InitCrypto 初始化加密层。enable=false 时不启用，全部走 v1 明文。
// 必须在 master/slave 启动 UDP 收发之前调用。
func InitCrypto(cfg CryptoConfig) error {
	mode := cfg.Mode
	if mode == "" {
		mode = ModeStrict
	}
	if mode != ModeOff && mode != ModeRelaxed && mode != ModeStrict {
		return fmt.Errorf("crypto.mode 非法: %q（可选 off/relaxed/strict）", mode)
	}

	// enable=false 或 mode=off 都表示不加密，无需密钥
	if !cfg.Enable || mode == ModeOff {
		cryptoRT.mu.Lock()
		cryptoRT.ready = false
		cryptoRT.mode = ModeOff
		cryptoRT.replay = nil
		cryptoRT.mu.Unlock()
		return nil
	}

	raw, err := resolveSecret(cfg.Secret)
	if err != nil {
		return err
	}
	if len(raw) != 32 {
		return fmt.Errorf("crypto.secret 解码后必须是 32 字节，实际 %d 字节", len(raw))
	}

	// 用 HMAC-SHA256 做域分离派生，避免把 PSK 直接当 AES key 使用。
	mac := hmac.New(sha256.New, raw)
	_, _ = mac.Write([]byte(kdfInfo))
	workKey := mac.Sum(nil)

	var keyID [keyIDLen]byte
	fillKeyID(&keyID, cfg.SlaveID)

	window := defaultTimeWindow
	if cfg.TimeWindow > 0 {
		window = time.Duration(cfg.TimeWindow) * time.Second
	}

	cryptoRT.mu.Lock()
	cryptoRT.ready = true
	cryptoRT.workKey = workKey
	cryptoRT.mode = mode
	cryptoRT.localKeyID = keyID
	cryptoRT.timeWindow = window
	cryptoRT.replay = newReplayGuard(window)
	cryptoRT.mu.Unlock()
	return nil
}

// resolveSecret 解析密钥：支持 ${ENV_NAME} 从环境变量读取。
// 值本身支持三种形式（按优先级）：
//  1. 64 字符 hex（32 字节）
//  2. base64 解码后恰好 32 字节
//  3. 其它任意明文口令（如 "commander"）——用 SHA256 派生出 32 字节，
//     master 与各 slave 口令一致即可正常通讯。这降低了使用门槛，
//     但明文口令强度取决于其本身复杂度，生产建议用长随机 hex。
func resolveSecret(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}") {
		name := strings.TrimSpace(s[2 : len(s)-1])
		s = os.Getenv(name)
		if s == "" {
			return nil, fmt.Errorf("环境变量 %s 未设置或为空（例：PowerShell 执行 $env:%s='commander'，或直接在 configs.yaml 写明文口令）", name, name)
		}
	}
	if s == "" {
		return nil, errors.New("crypto.secret 为空")
	}
	// 1) 64 字符 hex -> 32 字节
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil {
			return b, nil
		}
	}
	// 2) base64 解码结果恰好 32 字节
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	// 3) 明文口令（如 "commander"）：SHA256 派生出 32 字节。
	//    master 与各 slave 只要口令一致，派生密钥就一致。
	sum := sha256.Sum256([]byte(s))
	return sum[:], nil
}

// fillKeyID 把 slaveId 写入 16 字节 KeyID，右侧补 0；空值填全 '0'（master 发包用）。
func fillKeyID(dst *[keyIDLen]byte, s string) {
	copy(dst[:], "0000000000000000")
	if s != "" {
		copy(dst[:], s)
	}
}

func modeV2() bool {
	cryptoRT.mu.RLock()
	defer cryptoRT.mu.RUnlock()
	return cryptoRT.ready && cryptoRT.mode != ModeOff
}

func currentMode() CryptoMode {
	cryptoRT.mu.RLock()
	defer cryptoRT.mu.RUnlock()
	if !cryptoRT.ready {
		return ModeOff
	}
	return cryptoRT.mode
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// packetV2 把明文包封装成 v2 加密包。
func packetV2(cmd CommandCode, ctxId string, data []byte) ([]byte, error) {
	cryptoRT.mu.RLock()
	key := cryptoRT.workKey
	keyID := cryptoRT.localKeyID
	cryptoRT.mu.RUnlock()
	if len(key) != 32 {
		return nil, errors.New("加密密钥未初始化")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("生成 nonce 失败: %w", err)
	}

	header := make([]byte, headerV2Len)
	binary.BigEndian.PutUint32(header[0:4], magicV2)
	copy(header[4:20], keyID[:])
	binary.BigEndian.PutUint64(header[20:28], uint64(time.Now().UnixNano()))
	copy(header[28:40], nonce)
	header[40] = byte(cmd)
	ctx := ctxId
	if len(ctx) != 16 {
		ctx = "0000000000000000"
	}
	copy(header[41:57], ctx)

	// AAD 用独立副本，避免与 Seal 的输出缓冲区共享底层数组。
	aad := append([]byte(nil), header...)
	return gcm.Seal(header, nonce, data, aad), nil
}

// OpenPacket 校验并解开一个 UDP 包。返回 error 时调用方必须丢弃该包。
// 这是接收侧唯一应使用的入口；DecryptPacket 仅保留做裸解析（不做安全校验）。
func OpenPacket(packet []byte) (*Stream, error) {
	if len(packet) < 4 {
		return nil, ErrPacketTooShort
	}
	isV2 := binary.BigEndian.Uint32(packet[0:4]) == magicV2
	mode := currentMode()
	if !isV2 {
		if mode == ModeStrict {
			return nil, ErrPlaintextPacket
		}
		return parseV1(packet)
	}
	// off 模式下不处理加密包，保持"完全明文"语义（回滚期先把两端都切 off 即可）
	if mode == ModeOff {
		return nil, errors.New("off 模式拒绝加密包")
	}
	return openV2(packet)
}

// parseV1 解析明文包。Data 会被拷贝，避免复用接收缓冲区时的异步数据竞争。
func parseV1(packet []byte) (*Stream, error) {
	if len(packet) < 33 {
		return nil, ErrPacketTooShort
	}
	data := make([]byte, len(packet)-33)
	copy(data, packet[33:])
	return &Stream{
		Sign:    string(packet[0:16]),
		CtxId:   string(packet[16:32]),
		Command: CommandCode(packet[32]),
		Data:    data,
	}, nil
}

func openV2(packet []byte) (*Stream, error) {
	if len(packet) < headerV2Len+nonceLen {
		return nil, ErrPacketTooShort
	}
	header := packet[:headerV2Len]
	nonce := header[28:40]

	cryptoRT.mu.RLock()
	key := cryptoRT.workKey
	window := cryptoRT.timeWindow
	replay := cryptoRT.replay
	cryptoRT.mu.RUnlock()

	if len(key) != 32 || replay == nil || window <= 0 {
		return nil, errors.New("加密层未初始化，无法解析 v2 包")
	}

	// 1) 时间戳窗口（便宜的检查前置）
	ts := int64(binary.BigEndian.Uint64(header[20:28]))
	delta := time.Now().UnixNano() - ts
	if delta < 0 {
		delta = -delta
	}
	if delta > int64(window) {
		return nil, ErrStalePacket
	}

	// 2) GCM 认证 + 解密。认证通过前绝不写 replay 缓存，防止未认证包污染。
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, packet[headerV2Len:], header)
	if err != nil {
		return nil, ErrAuthFailed
	}

	// 3) 防重放（认证通过后）
	if !replay.check(ts, nonce) {
		return nil, ErrReplayPacket
	}

	return &Stream{
		Sign:    string(header[4:20]),
		CtxId:   string(header[41:57]),
		Command: CommandCode(header[40]),
		Data:    plain,
	}, nil
}

// replayGuard 基于时间戳+nonce 的去重器。
// 惰性 GC：仅在距离上次清理超过窗口时扫描，避免常驻 goroutine 泄漏。
type replayGuard struct {
	mu     sync.Mutex
	seen   map[string]time.Time
	lastGC time.Time
	window time.Duration
}

func newReplayGuard(window time.Duration) *replayGuard {
	return &replayGuard{
		seen:   make(map[string]time.Time, 1024),
		lastGC: time.Now(),
		window: window,
	}
}

func (r *replayGuard) check(ts int64, nonce []byte) bool {
	key := hex.EncodeToString(nonce) + ":" + fmt.Sprint(ts)
	now := time.Now()

	r.mu.Lock()
	defer r.mu.Unlock()

	if now.Sub(r.lastGC) >= r.window {
		for k, exp := range r.seen {
			if now.After(exp) {
				delete(r.seen, k)
			}
		}
		r.lastGC = now
	}
	if _, ok := r.seen[key]; ok {
		return false
	}
	if len(r.seen) >= maxReplayEntries {
		return false
	}
	r.seen[key] = now.Add(r.window)
	return true
}

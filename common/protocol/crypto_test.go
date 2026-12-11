package protocol

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// testSecret 是 32 字节的 hex 密钥（仅用于测试，不是生产密钥）
const testSecret = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func resetCrypto(t *testing.T, cfg CryptoConfig) {
	t.Helper()
	if err := InitCrypto(cfg); err != nil {
		t.Fatalf("InitCrypto 失败: %v", err)
	}
}

func TestPacketRoundTrip_Strict(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret, SlaveID: "node-01"})
	original := []byte(`{"cpu":42,"msg":"hello 加密"}`)
	pkt, err := Packet(CMD_ReportHostInfo, "1234567890abcdef", original)
	if err != nil {
		t.Fatalf("Packet 失败: %v", err)
	}
	if binary.BigEndian.Uint32(pkt[0:4]) != magicV2 {
		t.Fatal("期望生成 v2 包")
	}
	// 密文中不应出现明文
	if bytes.Contains(pkt, original) {
		t.Fatal("密文中泄露了明文数据")
	}
	s, err := OpenPacket(pkt)
	if err != nil {
		t.Fatalf("OpenPacket 失败: %v", err)
	}
	if s.Command != CMD_ReportHostInfo {
		t.Errorf("Command 不符: %v", s.Command)
	}
	if s.CtxId != "1234567890abcdef" {
		t.Errorf("CtxId 不符: %s", s.CtxId)
	}
	// KeyID 是固定 16 字节字段，slaveId 右侧以 '0' 补齐
	if !strings.HasPrefix(string(s.Sign), "node-01") || len(s.Sign) != 16 {
		t.Errorf("KeyID 不符: %q", s.Sign)
	}
	if !bytes.Equal(s.Data, original) {
		t.Errorf("Data 不符: %s", s.Data)
	}
}

func TestTamperHeaderRejected(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	pkt, _ := Packet(CMD_ReportHostInfo, "0000000000000000", []byte("secret data"))

	// 篡改命令码（明文头属于 AAD，必须认证失败）
	pkt[40] = byte(CMD_ProcessKill)
	if _, err := OpenPacket(pkt); err != ErrAuthFailed {
		t.Fatalf("篡改 Command 应被拒绝，实际: %v", err)
	}
}

func TestTamperCiphertextRejected(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	pkt, _ := Packet(CMD_ReportHostInfo, "0000000000000000", []byte("secret data"))
	pkt[len(pkt)-1] ^= 0x01 // 翻转 tag 一位
	if _, err := OpenPacket(pkt); err != ErrAuthFailed {
		t.Fatalf("篡改密文应被拒绝，实际: %v", err)
	}
}

func TestWrongSecretRejected(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	pkt, _ := Packet(CMD_ReportHostInfo, "0000000000000000", []byte("secret data"))

	// 换一把密钥
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: strings.Repeat("f", 64)})
	if _, err := OpenPacket(pkt); err != ErrAuthFailed {
		t.Fatalf("错误密钥应被拒绝，实际: %v", err)
	}
}

func TestReplayRejected(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	pkt, _ := Packet(CMD_Health, "0000000000000000", []byte("heartbeat"))
	if _, err := OpenPacket(pkt); err != nil {
		t.Fatalf("首次应成功: %v", err)
	}
	if _, err := OpenPacket(pkt); err != ErrReplayPacket {
		t.Fatalf("重放应被拒绝，实际: %v", err)
	}
}

func TestStalePacketRejected(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret, TimeWindow: 2})
	pkt, _ := Packet(CMD_Health, "0000000000000000", []byte("heartbeat"))
	// 把时间戳改为 1 小时前
	binary.BigEndian.PutUint64(pkt[20:28], uint64(time.Now().Add(-time.Hour).UnixNano()))
	if _, err := OpenPacket(pkt); err != ErrStalePacket {
		t.Fatalf("过期包应被拒绝，实际: %v", err)
	}
}

func TestModeOff_KeepsV1(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: false})
	pkt, err := Packet(CMD_Health, "1234567890abcdef", []byte("plain"))
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(pkt[0:4]) == magicV2 {
		t.Fatal("off 模式不应生成 v2 包")
	}
	s, err := OpenPacket(pkt)
	if err != nil || string(s.Data) != "plain" {
		t.Fatalf("off 模式应可解 v1 包, err=%v", err)
	}
}

func TestModeStrict_RejectsV1(t *testing.T) {
	// 先用 off 造一个 v1 包
	resetCrypto(t, CryptoConfig{Enable: false})
	plainPkt, _ := Packet(CMD_Health, "0000000000000000", []byte("plain"))

	// 切到 strict
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	if _, err := OpenPacket(plainPkt); err != ErrPlaintextPacket {
		t.Fatalf("strict 应拒绝明文包，实际: %v", err)
	}
}

func TestModeRelaxed_AcceptsBoth(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: false})
	plainPkt, _ := Packet(CMD_Health, "0000000000000000", []byte("plain"))

	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeRelaxed, Secret: testSecret})
	if _, err := OpenPacket(plainPkt); err != nil {
		t.Fatalf("relaxed 应接受明文包: %v", err)
	}
	encPkt, _ := Packet(CMD_Health, "0000000000000000", []byte("encrypted"))
	if _, err := OpenPacket(encPkt); err != nil {
		t.Fatalf("relaxed 应接受加密包: %v", err)
	}
}

func TestModeOff_RejectsV2(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret})
	encPkt, _ := Packet(CMD_Health, "0000000000000000", []byte("encrypted"))

	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeOff})
	if _, err := OpenPacket(encPkt); err == nil {
		t.Fatal("off 模式应拒绝 v2 加密包")
	}
}

func TestEnvSecretResolution(t *testing.T) {
	t.Setenv("TEST_UDP_SECRET", testSecret)
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: "${TEST_UDP_SECRET}"})
	pkt, err := Packet(CMD_Health, "0000000000000000", []byte("x"))
	if err != nil {
		t.Fatalf("环境变量密钥应可用: %v", err)
	}
	if _, err := OpenPacket(pkt); err != nil {
		t.Fatalf("OpenPacket 失败: %v", err)
	}
}

func TestPlainTextPassphrase(t *testing.T) {
	// 明文口令 "commander" 通过 SHA256 派生，两端口令一致即可互通
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: "commander", SlaveID: "node-a"})
	pkt, err := Packet(CMD_Health, "0000000000000000", []byte("hello"))
	if err != nil {
		t.Fatalf("明文口令加密失败: %v", err)
	}
	// 模拟另一端用相同口令
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: "commander"})
	s, err := OpenPacket(pkt)
	if err != nil {
		t.Fatalf("相同明文口令应能解密: %v", err)
	}
	if string(s.Data) != "hello" {
		t.Errorf("数据不符: %s", s.Data)
	}
}

func TestConcurrentPacketOpen(t *testing.T) {
	resetCrypto(t, CryptoConfig{Enable: true, Mode: ModeStrict, Secret: testSecret, TimeWindow: 60})
	done := make(chan error, 100)
	for i := 0; i < 100; i++ {
		go func() {
			pkt, err := Packet(CMD_Health, "0000000000000000", []byte("c"))
			if err != nil {
				done <- err
				return
			}
			_, err = OpenPacket(pkt)
			done <- err
		}()
	}
	for i := 0; i < 100; i++ {
		if err := <-done; err != nil {
			t.Errorf("并发加解密失败: %v", err)
		}
	}
}

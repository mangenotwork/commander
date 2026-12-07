package protocol

import (
	"testing"
)

// TestTxCloseAllowsLateResponse 验证请求关闭之后，slave 迟到的 UDP 响应
// 仍然可以安全发送，不会 panic（这是之前页面卡死修复中的关键点）。
func TestTxCloseAllowsLateResponse(t *testing.T) {
	const request = "test-request-id"
	Set(request)
	tx, err := Get(request)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	Close(request)
	// 关闭后再次发送，必须不 panic 且不阻塞
	tx.SendData("late response")
	tx.SendErr(nil)
	tx.SendStop()
	if _, err := Get(request); err == nil {
		t.Fatalf("request should be removed after Close")
	}
}

// TestTxSendDataNonBlocking 验证即使没有接收方，响应发送也不会永久阻塞。
func TestTxSendDataNonBlocking(t *testing.T) {
	const request = "test-request-id-2"
	Set(request)
	tx, err := Get(request)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer Close(request)
	tx.SendData("first")
	tx.SendData("second") // 缓冲已满时丢弃，不应阻塞
	select {
	case data := <-tx.Data:
		if data != "first" {
			t.Fatalf("unexpected data: %v", data)
		}
	default:
		t.Fatalf("expected first response in buffer")
	}
}

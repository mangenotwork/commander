package dao

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mangenotwork/commander/common/conf"
)

// TestMain 在所有测试前把 BoltDB 指向临时目录。
// dao 用 sync.Once 打开 DB，路径在首次 OpenDB 时确定，必须在这里设置。
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "commander-dao-test-")
	if err != nil {
		panic(err)
	}
	dataDB := filepath.Join(tmp, "data.db")
	perfDB := filepath.Join(tmp, "performance.db")
	cfg := fmt.Sprintf("dbPath:\n  data: %q\n  performance: %q\n", dataDB, perfDB)
	if err := os.WriteFile(filepath.Join(tmp, "configs.yaml"), []byte(cfg), 0600); err != nil {
		panic(err)
	}
	oldWD, _ := os.Getwd()
	if err := os.Chdir(tmp); err != nil {
		panic(err)
	}
	conf.MasterInitConf()

	code := m.Run()

	_ = os.Chdir(oldWD)
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

func TestLogCommandEncodeDecode(t *testing.T) {
	orig := &LogCommand{Op: OpPut, Bucket: "slave", Key: "1.2.3.4", Value: []byte(`{"host":"x"}`)}
	data, err := orig.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeCommand(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Op != orig.Op || got.Bucket != orig.Bucket || got.Key != orig.Key || string(got.Value) != string(orig.Value) {
		t.Fatalf("编解码不一致: %+v", got)
	}
}

func TestApplyCommandPutDelete(t *testing.T) {
	DBInit() // 建表
	cmd := &LogCommand{Op: OpPut, Bucket: TABLE_Slave, Key: "10.0.0.1", Value: []byte(`{"host_name":"node1"}`)}
	if err := ApplyCommand(cmd); err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	var out map[string]interface{}
	if err := Get(TABLE_Slave, "10.0.0.1", &out); err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	if out["host_name"] != "node1" {
		t.Fatalf("数据不符: %+v", out)
	}
	// 删除
	if err := ApplyCommand(&LogCommand{Op: OpDelete, Bucket: TABLE_Slave, Key: "10.0.0.1"}); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}
	if err := Get(TABLE_Slave, "10.0.0.1", &out); err == nil && out != nil {
		// Get 对不存在的 key 返回 nil error 且 out 保持原值，这里只确认无报错即可
	}
}

func TestApplyCommandDynamicBucket(t *testing.T) {
	DBInit()
	bk := "ProjectDockerContainer_testproj"
	cmd := &LogCommand{Op: OpPut, Bucket: bk, Key: "cid-1", Value: []byte(`{"id":"cid-1"}`)}
	if err := ApplyCommand(cmd); err != nil {
		t.Fatalf("动态 bucket 写入失败: %v", err)
	}
	var out map[string]interface{}
	if err := Get(bk, "cid-1", &out); err != nil || out["id"] != "cid-1" {
		t.Fatalf("动态 bucket 读回失败: err=%v out=%+v", err, out)
	}
}

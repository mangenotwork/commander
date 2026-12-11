// Commander master 账号维护工具
//
// 用途：忘记密码、误删账号、IP 被登录失败策略锁定时，直接操作 master 的
// BoltDB 数据文件，完成账号重置或清除登录锁定。必须在本机执行，且执行前
// 需要先停止 master（BoltDB 是单进程独占的，运行中会打开失败）。
//
// 用法（在 master 目录下执行）：
//   go run ./cmd/resetpass -db <data.db 路径> -show
//   go run ./cmd/resetpass -db <data.db 路径> -account admin -password 新密码
//   go run ./cmd/resetpass -db <data.db 路径> -clear
//
// 参数：
//   -db        必填，master configs.yaml 中 dbPath.data 对应的文件
//   -account   新账号，留空则沿用当前账号
//   -password  新密码（明文，写入时统一转 MD5）
//   -show      只查看当前账号与锁定状态，不做修改
//   -clear     删除账号记录，下次启动 master 会重新进入首次注册流程
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/boltdb/bolt"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/utils"
)

const (
	tableUser     = "user"
	keyUser       = "user"
	tableSecurity = "security"
	keyWhitelist  = "whitelist"
	lockPrefix    = "lock:"
)

func main() {
	dbPath := flag.String("db", "", "master 数据库文件路径（configs.yaml 的 dbPath.data）")
	account := flag.String("account", "", "新账号，留空表示沿用当前账号")
	password := flag.String("password", "", "新密码（明文，写入时转 MD5）")
	showOnly := flag.Bool("show", false, "只查看当前账号状态")
	clearUser := flag.Bool("clear", false, "删除账号记录（下次启动 master 进入首次注册）")
	flag.Parse()

	if *dbPath == "" {
		fmt.Println("缺少参数：请用 -db 指定数据库文件，例如 -db ./db/data.db")
		flag.Usage()
		os.Exit(2)
	}
	isReset := !*showOnly && !*clearUser && strings.TrimSpace(*account) != "" && *password != ""
	if _, err := os.Stat(*dbPath); err != nil && !isReset {
		fmt.Printf("找不到数据库文件：%s\n", *dbPath)
		fmt.Println("提示：确认 -db 路径正确；若确属首次初始化，可带上 -account/-password 由本工具创建。")
		os.Exit(2)
	}

	db, err := bolt.Open(*dbPath, 0600, &bolt.Options{Timeout: 10 * time.Second})
	if err != nil {
		fmt.Printf("打开数据库失败：%v\n", err)
		fmt.Println("提示：master 正在运行时数据库被独占，请先停止 master（或 docker stop 容器）再执行本工具。")
		os.Exit(1)
	}
	defer db.Close()

	if err := ensureBuckets(db); err != nil {
		fmt.Printf("初始化数据表失败：%v\n", err)
		os.Exit(1)
	}

	user, err := readUser(db)
	if err != nil {
		fmt.Printf("读取账号信息失败：%v\n", err)
		os.Exit(1)
	}

	locks, err := countLocks(db)
	if err != nil {
		fmt.Printf("读取锁定记录失败：%v\n", err)
		os.Exit(1)
	}

	whitelist, err := readWhitelist(db)
	if err != nil {
		fmt.Printf("读取白名单失败：%v\n", err)
		os.Exit(1)
	}

	switch {
	case *showOnly:
		printUser(user, locks, whitelist)
		return
	case *clearUser:
		if err := clearUserAndLocks(db); err != nil {
			fmt.Printf("清除失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("已删除账号记录并清除全部登录锁定。")
		fmt.Println("请启动 master，然后在登录页按提示创建新账号。")
		return
	}

	// 重置账号密码
	newAccount := strings.TrimSpace(*account)
	if newAccount == "" && user != nil {
		newAccount = user.Account
	}
	if newAccount == "" {
		fmt.Println("数据库中没有账号记录，请用 -account 指定要创建的账号。")
		os.Exit(2)
	}
	if *password == "" {
		fmt.Println("缺少参数：-password 新密码（明文）")
		os.Exit(2)
	}
	if len(*password) < 8 {
		fmt.Println("密码长度至少 8 位（与登录页注册校验保持一致）。")
		os.Exit(2)
	}

	newUser := &entity.User{
		Account:            newAccount,
		Password:           utils.MD5String(*password),
		CreateTime:         time.Now().Unix(),
		PasswordUpdateTime: time.Now().Unix(),
	}
	if user != nil {
		// 保留创建时间与上次登录时间，避免丢失历史信息
		if user.CreateTime > 0 {
			newUser.CreateTime = user.CreateTime
		}
		newUser.LastLoginTime = user.LastLoginTime
		newUser.IsWhite = user.IsWhite
	}

	if err := writeUser(db, newUser); err != nil {
		fmt.Printf("写入账号失败：%v\n", err)
		os.Exit(1)
	}
	cleared, err := clearLocks(db)
	if err != nil {
		fmt.Printf("清除登录锁定失败：%v\n", err)
		os.Exit(1)
	}

	fmt.Println("账号已重置：")
	fmt.Printf("    账号      : %s\n", newUser.Account)
	fmt.Printf("    密码 MD5  : %s\n", newUser.Password)
	fmt.Printf("    已清除锁定: %d 条\n", cleared)
	fmt.Println("请启动 master 后使用新密码登录。修改后的密码有效期为配置的轮换周期，登录后可在「设置」中再改。")
}

func ensureBuckets(db *bolt.DB) error {
	return db.Update(func(tx *bolt.Tx) error {
		for _, name := range []string{tableUser, tableSecurity} {
			if tx.Bucket([]byte(name)) == nil {
				if _, err := tx.CreateBucket([]byte(name)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func readUser(db *bolt.DB) (*entity.User, error) {
	var user *entity.User
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(tableUser))
		if b == nil {
			return nil
		}
		buf := b.Get([]byte(keyUser))
		if len(buf) == 0 {
			return nil
		}
		return json.Unmarshal(buf, &user)
	})
	return user, err
}

func writeUser(db *bolt.DB, user *entity.User) error {
	value, err := utils.Any2JsonB(user)
	if err != nil {
		return err
	}
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(tableUser))
		if b == nil {
			return fmt.Errorf("未找到 %s 表", tableUser)
		}
		return b.Put([]byte(keyUser), value)
	})
}

func readWhitelist(db *bolt.DB) ([]string, error) {
	var list []string
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(tableSecurity))
		if b == nil {
			return nil
		}
		buf := b.Get([]byte(keyWhitelist))
		if len(buf) == 0 {
			return nil
		}
		return json.Unmarshal(buf, &list)
	})
	return list, err
}

func countLocks(db *bolt.DB) (int, error) {	count := 0
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(tableSecurity))
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			if strings.HasPrefix(string(k), lockPrefix) {
				count++
			}
		}
		return nil
	})
	return count, err
}

func clearLocks(db *bolt.DB) (int, error) {
	cleared := 0
	err := db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(tableSecurity))
		if b == nil {
			return nil
		}
		var keys [][]byte
		c := b.Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			if strings.HasPrefix(string(k), lockPrefix) {
				keys = append(keys, k)
			}
		}
		for _, k := range keys {
			if err := b.Delete(k); err != nil {
				return err
			}
			cleared++
		}
		return nil
	})
	return cleared, err
}

func clearUserAndLocks(db *bolt.DB) error {
	return db.Update(func(tx *bolt.Tx) error {
		if b := tx.Bucket([]byte(tableUser)); b != nil {
			if err := b.Delete([]byte(keyUser)); err != nil {
				return err
			}
		}
		b := tx.Bucket([]byte(tableSecurity))
		if b == nil {
			return nil
		}
		var keys [][]byte
		c := b.Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			if strings.HasPrefix(string(k), lockPrefix) {
				keys = append(keys, k)
			}
		}
		for _, k := range keys {
			if err := b.Delete(k); err != nil {
				return err
			}
		}
		return nil
	})
}

func printUser(user *entity.User, locks int, whitelist []string) {
	fmt.Println("当前 master 账号信息：")
	if user == nil || user.Account == "" {
		fmt.Println("    账号      : （无，登录页会进入首次注册流程）")
	} else {
		fmt.Printf("    账号      : %s\n", user.Account)
		if user.CreateTime > 0 {
			fmt.Printf("    创建时间  : %s\n", utils.Unix2Date(user.CreateTime))
		}
		if user.PasswordUpdateTime > 0 {
			fmt.Printf("    改密时间  : %s\n", utils.Unix2Date(user.PasswordUpdateTime))
		}
		if user.LastLoginTime > 0 {
			fmt.Printf("    上次登录  : %s\n", utils.Unix2Date(user.LastLoginTime))
		}
	}
	fmt.Printf("    登录锁定  : %d 条\n", locks)
	if len(whitelist) == 0 {
		fmt.Println("    IP 白名单 : 未启用（任何 IP 都可登录）")
	} else {
		fmt.Printf("    IP 白名单 : 已启用，共 %d 条\n", len(whitelist))
		for _, ip := range whitelist {
			fmt.Printf("                - %s\n", ip)
		}
		fmt.Println("    注意      : 白名单启用后，仅列表内 IP 可登录；当前机器 IP 不在列表时会提示禁止登录。")
	}
}

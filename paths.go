package main

import (
	"log"
	"os"
	"path/filepath"
)

// fileStoreRoot 返回共享文件的根目录；进程启动后在其中建自己的实例子目录。
// 用配置目录而不是缓存目录：macOS 的 cache_delete 会清 ~/Library/Caches，
// 运行中的进程 staging 目录被删后所有上传都会 file_storage_failed。
func fileStoreRoot() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("cannot locate config dir, shared files fall back to temp: %v", err)
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Puffpin", "files")
}

// subscriptionStorePath 返回订阅 JSON 的固定位置。配置目录取不到时退回临时
// 目录并打日志，工具仍可用，只是重启后订阅可能丢失。
func subscriptionStorePath() string {
	return configFilePath("subscriptions.json")
}

func configFilePath(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("无法定位配置目录，%s 改用临时目录: %v", name, err)
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Puffpin", name)
}

// httpsCertDir 返回本地 CA 和服务器证书的目录；证书必须跨重启保留，
// 所以配置目录取不到时直接终止启动，不退回临时目录。
func httpsCertDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatalf("cannot locate config dir for https certificates: %v", err)
	}
	return filepath.Join(dir, "Puffpin", "https")
}

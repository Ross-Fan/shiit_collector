package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"shiit_collector/client"
	"shiit_collector/config"
	"shiit_collector/storage"
)

func main() {
	// 解析命令行参数
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	flag.Parse()

	// 加载配置
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	log.Printf("配置加载成功，订阅交易对: %v", cfg.Symbols)

	// 初始化存储
	store, err := storage.NewStorage(
		cfg.Storage.DataDir,
		cfg.Storage.BatchSize,
		cfg.Storage.FlushInterval,
	)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	// 初始化 WebSocket 客户端
	wsClient := client.NewClient(
		cfg.WebSocket.BaseURL,
		cfg.Symbols,
		cfg.WebSocket.ReconnectInterval,
		cfg.WebSocket.PingInterval,
		store,
	)

	// 启动客户端
	wsClient.Start()
	log.Printf("数据采集器已启动，按 Ctrl+C 优雅退出")

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Printf("收到退出信号，正在关闭...")

	// 优雅关闭
	// 1. 停止 WebSocket 接收
	wsClient.Stop()

	// 2. 刷新缓冲区
	log.Printf("正在刷新缓冲区...")
	store.Flush()

	// 3. 关闭数据库
	log.Printf("正在关闭数据库...")
	if err := store.Close(); err != nil {
		log.Printf("关闭数据库失败: %v", err)
	}

	log.Printf("采集器已安全退出")
}

package client

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"shiit_collector/models"
	"shiit_collector/storage"
)

// Client WebSocket 客户端
type Client struct {
	baseURL           string
	symbols           []string
	reconnectInterval time.Duration
	pingInterval      time.Duration
	storage           *storage.Storage

	conn   *websocket.Conn
	connMu sync.Mutex

	stopCh chan struct{}
	doneCh chan struct{}
}

// NewClient 创建 WebSocket 客户端
func NewClient(baseURL string, symbols []string, reconnectInterval, pingInterval int, storage *storage.Storage) *Client {
	return &Client{
		baseURL:           baseURL,
		symbols:           symbols,
		reconnectInterval: time.Duration(reconnectInterval) * time.Second,
		pingInterval:      time.Duration(pingInterval) * time.Second,
		storage:           storage,
		stopCh:            make(chan struct{}),
		doneCh:            make(chan struct{}),
	}
}

// buildURL 构建 Combined Streams URL
func (c *Client) buildURL() string {
	var streams []string
	for _, symbol := range c.symbols {
		sym := strings.ToLower(symbol)
		streams = append(streams, fmt.Sprintf("%s@aggTrade", sym))
		streams = append(streams, fmt.Sprintf("%s@depth5@100ms", sym))
	}
	return fmt.Sprintf("%s/stream?streams=%s", c.baseURL, strings.Join(streams, "/"))
}

// Start 启动客户端
func (c *Client) Start() {
	go c.run()
}

// run 运行主循环
func (c *Client) run() {
	defer close(c.doneCh)

	for {
		select {
		case <-c.stopCh:
			return
		default:
			if err := c.connect(); err != nil {
				log.Printf("连接失败: %v, %v 后重试", err, c.reconnectInterval)
				select {
				case <-c.stopCh:
					return
				case <-time.After(c.reconnectInterval):
					continue
				}
			}

			c.readLoop()
		}
	}
}

// connect 建立 WebSocket 连接
func (c *Client) connect() error {
	url := c.buildURL()
	log.Printf("连接到: %s", url)

	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("WebSocket 连接失败: %w", err)
	}

	c.connMu.Lock()
	c.conn = conn
	c.connMu.Unlock()

	log.Printf("WebSocket 连接成功")
	return nil
}

// readLoop 消息读取循环
func (c *Client) readLoop() {
	// 启动 Ping 协程
	pingDone := make(chan struct{})
	go c.pingLoop(pingDone)

	defer func() {
		close(pingDone)
		c.connMu.Lock()
		if c.conn != nil {
			c.conn.Close()
			c.conn = nil
		}
		c.connMu.Unlock()
	}()

	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		c.connMu.Lock()
		conn := c.conn
		c.connMu.Unlock()

		if conn == nil {
			return
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			log.Printf("读取消息失败: %v", err)
			return
		}

		c.handleMessage(message)
	}
}

// pingLoop Ping 心跳循环
func (c *Client) pingLoop(done chan struct{}) {
	ticker := time.NewTicker(c.pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.connMu.Lock()
			conn := c.conn
			c.connMu.Unlock()

			if conn != nil {
				if err := conn.WriteMessage(websocket.PongMessage, nil); err != nil {
					log.Printf("发送 Pong 失败: %v", err)
				}
			}
		}
	}
}

// handleMessage 处理接收到的消息
func (c *Client) handleMessage(message []byte) {
	var combined models.CombinedStreamMessage
	if err := json.Unmarshal(message, &combined); err != nil {
		log.Printf("解析消息失败: %v", err)
		return
	}

	// 根据 stream 名称判断数据类型
	if strings.Contains(combined.Stream, "@aggTrade") {
		c.handleAggTrade(combined.Data)
	} else if strings.Contains(combined.Stream, "@depth") {
		c.handleDepthUpdate(combined.Data)
	}
}

// handleAggTrade 处理归集成交数据
func (c *Client) handleAggTrade(data json.RawMessage) {
	trade := models.GetAggTrade()
	defer models.PutAggTrade(trade)

	if err := json.Unmarshal(data, trade); err != nil {
		log.Printf("解析 AggTrade 失败: %v", err)
		return
	}

	c.storage.WriteAggTrade(trade)
}

// handleDepthUpdate 处理深度数据
func (c *Client) handleDepthUpdate(data json.RawMessage) {
	depth := models.GetDepthUpdate()
	defer models.PutDepthUpdate(depth)

	if err := json.Unmarshal(data, depth); err != nil {
		log.Printf("解析 DepthUpdate 失败: %v", err)
		return
	}

	c.storage.WriteDepthUpdate(depth)
}

// Stop 停止客户端
func (c *Client) Stop() {
	close(c.stopCh)

	c.connMu.Lock()
	if c.conn != nil {
		c.conn.Close()
	}
	c.connMu.Unlock()

	<-c.doneCh
	log.Printf("WebSocket 客户端已停止")
}

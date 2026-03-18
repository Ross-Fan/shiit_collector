📥 币安原始行情数据采集器 (Raw Data Collector) 规范
1. 核心目标
使用 Golang 构建一个高性能采集器，订阅币安合约 WebSocket，将 @aggTrade 和 @depth5@100ms 的所有原始字段不加改动地持久化到 SQLite3 中，为高频回测提供最真实的数据源。
2. 数据结构定义 (Models)
请严格按照以下结构体进行解析和映射：
go
// 原始归集成交数据
type AggTrade struct {
    EventType    string `json:"e"` // 事件类型
    EventTime    int64  `json:"E"` // 事件时间
    Symbol       string `json:"s"` // 交易对
    AggTradeID   int64  `json:"a"` // 归集成交ID
    Price        string `json:"p"` // 成交价格
    Quantity     string `json:"q"` // 成交数量
    FirstTradeID int64  `json:"f"` // 被归集的首个ID
    LastTradeID  int64  `json:"l"` // 被归集的末个ID
    TradeTime    int64  `json:"T"` // 成交时间
    IsBuyerMaker bool   `json:"m"` // 是否为主动卖盘 (Market Sell)
}

// 原始深度更新数据 (L2 Snapshot)
type DepthUpdate struct {
    EventType     string     `json:"e"` 
    EventTime     int64      `json:"E"` 
    TransactTime  int64      `json:"T"` 
    Symbol        string     `json:"s"` 
    FirstUpdateID int64      `json:"U"` 
    LastUpdateID  int64      `json:"u"` 
    Bids          [][]string `json:"b"` // [[价格, 数量], ...]
    Asks          [][]string `json:"a"` 
}
请谨慎使用此类代码。

3. 数据库表设计 (Schema)
使用 SQLite3 存储，Bids 和 Asks 字段以 JSON 字符串 格式存储。
Table agg_trades: 字段包含 e, E, s, a, p, q, f, l, T, m。
Table depth_updates: 字段包含 e, E, T, s, U, u, b, a。
4. 核心工程要求 (Claude Implementation)
A. 批量事务写入 (Performance)
必须实现 Buffer + Batch Transaction。
设定 BatchSize = 1000 或 TimeInterval = 2s 触发写入。
开启 SQLite 性能模式：PRAGMA journal_mode=WAL; PRAGMA synchronous=OFF;。
B. 灵活的流订阅 (WebSocket)
支持从 config.yaml 动态加载交易对。
使用 Combined Streams 格式订阅：wss://://fstream.binance.com...。
实现 pong 心跳响应，确保连接存活。
C. 资源复用 (GC Optimization)
在高频流下，请使用 sync.Pool 复用 AggTrade 和 DepthUpdate 对象，减少内存分配压力。
5. 具体的 Claude 指令集 (Prompts)
第一阶段：存储层实现
"请使用 modernc.org/sqlite (无 CGO 版本) 或 go-sqlite3 实现 storage 模块。创建两张表存储上述原始数据。编写一个 BatchWriter 函数，能够接收 Channel 传来的数据并利用事务批量写入。注意：Depth 的 Bids/Asks 请序列化为 JSON 字符串存储。"
第二阶段：网络层实现
"编写 client 模块。订阅币安合约的原始数据流。要求支持多个交易对，并能自动处理掉线重连。收到原始 JSON 后，直接反序列化到对应的 Raw 结构体中并发送给存储模块。"
第三阶段：优雅关闭
"在 main.go 中处理系统信号。当用户按下 Ctrl+C 时，先停止 WebSocket 接收，然后调用 Flush 函数将缓冲区中剩余的数据强制写入 SQLite，最后关闭数据库连接。"
🛠️ 专家提示：
数据量警告： 山寨币合约的 depth5@100ms 数据量极大（10个币一小时约 36 万行数据）。请务必实现按天自动分库（例如 20231027_data.db），否则单个 SQLite 文件超过 10GB 后，索引性能会大幅下降。

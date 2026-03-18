package models

import (
	"encoding/json"
	"sync"
)

// AggTrade 原始归集成交数据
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

// DepthUpdate 原始深度更新数据 (L2 Snapshot)
type DepthUpdate struct {
	EventType     string     `json:"e"` // 事件类型
	EventTime     int64      `json:"E"` // 事件时间
	TransactTime  int64      `json:"T"` // 交易时间
	Symbol        string     `json:"s"` // 交易对
	FirstUpdateID int64      `json:"U"` // 首次更新ID
	LastUpdateID  int64      `json:"u"` // 最终更新ID
	Bids          [][]string `json:"b"` // [[价格, 数量], ...]
	Asks          [][]string `json:"a"` // [[价格, 数量], ...]
}

// CombinedStreamMessage 组合流消息包装
type CombinedStreamMessage struct {
	Stream string          `json:"stream"`
	Data   json.RawMessage `json:"data"`
}

// Reset 重置 AggTrade 对象
func (t *AggTrade) Reset() {
	t.EventType = ""
	t.EventTime = 0
	t.Symbol = ""
	t.AggTradeID = 0
	t.Price = ""
	t.Quantity = ""
	t.FirstTradeID = 0
	t.LastTradeID = 0
	t.TradeTime = 0
	t.IsBuyerMaker = false
}

// Reset 重置 DepthUpdate 对象
func (d *DepthUpdate) Reset() {
	d.EventType = ""
	d.EventTime = 0
	d.TransactTime = 0
	d.Symbol = ""
	d.FirstUpdateID = 0
	d.LastUpdateID = 0
	d.Bids = d.Bids[:0]
	d.Asks = d.Asks[:0]
}

// AggTradePool AggTrade 对象池，用于减少 GC 压力
var AggTradePool = sync.Pool{
	New: func() interface{} {
		return &AggTrade{}
	},
}

// DepthUpdatePool DepthUpdate 对象池，用于减少 GC 压力
var DepthUpdatePool = sync.Pool{
	New: func() interface{} {
		return &DepthUpdate{
			Bids: make([][]string, 0, 5),
			Asks: make([][]string, 0, 5),
		}
	},
}

// GetAggTrade 从对象池获取 AggTrade
func GetAggTrade() *AggTrade {
	return AggTradePool.Get().(*AggTrade)
}

// PutAggTrade 将 AggTrade 放回对象池
func PutAggTrade(t *AggTrade) {
	t.Reset()
	AggTradePool.Put(t)
}

// GetDepthUpdate 从对象池获取 DepthUpdate
func GetDepthUpdate() *DepthUpdate {
	return DepthUpdatePool.Get().(*DepthUpdate)
}

// PutDepthUpdate 将 DepthUpdate 放回对象池
func PutDepthUpdate(d *DepthUpdate) {
	d.Reset()
	DepthUpdatePool.Put(d)
}

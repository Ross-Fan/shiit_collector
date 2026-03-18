package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"shiit_collector/models"
)

// Storage 数据存储管理器
type Storage struct {
	dataDir       string
	batchSize     int
	flushInterval time.Duration

	mu          sync.Mutex
	currentDate string
	db          *sql.DB

	// 缓冲区
	aggTradeBuffer  []*models.AggTrade
	depthBuffer     []*models.DepthUpdate
	bufferMu        sync.Mutex

	// 控制通道
	stopCh   chan struct{}
	doneCh   chan struct{}
	flushCh  chan struct{}
}

// NewStorage 创建存储管理器
func NewStorage(dataDir string, batchSize int, flushIntervalSec int) (*Storage, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}

	s := &Storage{
		dataDir:         dataDir,
		batchSize:       batchSize,
		flushInterval:   time.Duration(flushIntervalSec) * time.Second,
		aggTradeBuffer:  make([]*models.AggTrade, 0, batchSize),
		depthBuffer:     make([]*models.DepthUpdate, 0, batchSize),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
		flushCh:         make(chan struct{}, 1),
	}

	// 初始化当天数据库
	if err := s.ensureDB(); err != nil {
		return nil, err
	}

	// 启动定时刷新协程
	go s.flushLoop()

	return s, nil
}

// ensureDB 确保当天数据库已打开
func (s *Storage) ensureDB() error {
	today := time.Now().Format("20060102")

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentDate == today && s.db != nil {
		return nil
	}

	// 关闭旧数据库
	if s.db != nil {
		s.db.Close()
	}

	// 打开新数据库
	dbPath := filepath.Join(s.dataDir, fmt.Sprintf("%s_data.db", today))
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return fmt.Errorf("打开数据库失败: %w", err)
	}

	// 设置 SQLite 性能优化
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=OFF",
		"PRAGMA cache_size=10000",
		"PRAGMA temp_store=MEMORY",
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return fmt.Errorf("设置 PRAGMA 失败: %w", err)
		}
	}

	// 创建表
	if err := s.createTables(db); err != nil {
		db.Close()
		return err
	}

	s.db = db
	s.currentDate = today
	log.Printf("已打开数据库: %s", dbPath)

	return nil
}

// createTables 创建数据表
func (s *Storage) createTables(db *sql.DB) error {
	// 创建 agg_trades 表
	// 列名说明: event_type(e), event_time(E), symbol(s), agg_trade_id(a),
	//          price(p), quantity(q), first_trade_id(f), last_trade_id(l), trade_time(T), is_buyer_maker(m)
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS agg_trades (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_type TEXT,
			event_time INTEGER,
			symbol TEXT,
			agg_trade_id INTEGER,
			price TEXT,
			quantity TEXT,
			first_trade_id INTEGER,
			last_trade_id INTEGER,
			trade_time INTEGER,
			is_buyer_maker INTEGER
		)
	`)
	if err != nil {
		return fmt.Errorf("创建 agg_trades 表失败: %w", err)
	}

	// 创建 depth_updates 表
	// 列名说明: event_type(e), event_time(E), transact_time(T), symbol(s),
	//          first_update_id(U), last_update_id(u), bids(b), asks(a)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS depth_updates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_type TEXT,
			event_time INTEGER,
			transact_time INTEGER,
			symbol TEXT,
			first_update_id INTEGER,
			last_update_id INTEGER,
			bids TEXT,
			asks TEXT
		)
	`)
	if err != nil {
		return fmt.Errorf("创建 depth_updates 表失败: %w", err)
	}

	// 创建索引
	indexQueries := []string{
		"CREATE INDEX IF NOT EXISTS idx_agg_trades_symbol ON agg_trades(symbol)",
		"CREATE INDEX IF NOT EXISTS idx_agg_trades_time ON agg_trades(trade_time)",
		"CREATE INDEX IF NOT EXISTS idx_depth_symbol ON depth_updates(symbol)",
		"CREATE INDEX IF NOT EXISTS idx_depth_time ON depth_updates(event_time)",
	}
	for _, query := range indexQueries {
		if _, err := db.Exec(query); err != nil {
			return fmt.Errorf("创建索引失败: %w", err)
		}
	}

	return nil
}

// WriteAggTrade 写入归集成交数据到缓冲区
func (s *Storage) WriteAggTrade(trade *models.AggTrade) {
	s.bufferMu.Lock()
	// 复制数据以避免池对象被复用后数据丢失
	tradeCopy := &models.AggTrade{
		EventType:    trade.EventType,
		EventTime:    trade.EventTime,
		Symbol:       trade.Symbol,
		AggTradeID:   trade.AggTradeID,
		Price:        trade.Price,
		Quantity:     trade.Quantity,
		FirstTradeID: trade.FirstTradeID,
		LastTradeID:  trade.LastTradeID,
		TradeTime:    trade.TradeTime,
		IsBuyerMaker: trade.IsBuyerMaker,
	}
	s.aggTradeBuffer = append(s.aggTradeBuffer, tradeCopy)
	needFlush := len(s.aggTradeBuffer) >= s.batchSize
	s.bufferMu.Unlock()

	if needFlush {
		s.triggerFlush()
	}
}

// WriteDepthUpdate 写入深度数据到缓冲区
func (s *Storage) WriteDepthUpdate(depth *models.DepthUpdate) {
	s.bufferMu.Lock()
	// 复制数据
	depthCopy := &models.DepthUpdate{
		EventType:     depth.EventType,
		EventTime:     depth.EventTime,
		TransactTime:  depth.TransactTime,
		Symbol:        depth.Symbol,
		FirstUpdateID: depth.FirstUpdateID,
		LastUpdateID:  depth.LastUpdateID,
		Bids:          make([][]string, len(depth.Bids)),
		Asks:          make([][]string, len(depth.Asks)),
	}
	for i, bid := range depth.Bids {
		depthCopy.Bids[i] = make([]string, len(bid))
		copy(depthCopy.Bids[i], bid)
	}
	for i, ask := range depth.Asks {
		depthCopy.Asks[i] = make([]string, len(ask))
		copy(depthCopy.Asks[i], ask)
	}
	s.depthBuffer = append(s.depthBuffer, depthCopy)
	needFlush := len(s.depthBuffer) >= s.batchSize
	s.bufferMu.Unlock()

	if needFlush {
		s.triggerFlush()
	}
}

// triggerFlush 触发刷新
func (s *Storage) triggerFlush() {
	select {
	case s.flushCh <- struct{}{}:
	default:
	}
}

// flushLoop 定时刷新循环
func (s *Storage) flushLoop() {
	ticker := time.NewTicker(s.flushInterval)
	defer ticker.Stop()
	defer close(s.doneCh)

	for {
		select {
		case <-s.stopCh:
			s.flush()
			return
		case <-ticker.C:
			s.flush()
		case <-s.flushCh:
			s.flush()
		}
	}
}

// flush 将缓冲区数据刷新到数据库
func (s *Storage) flush() {
	// 检查是否需要切换数据库
	if err := s.ensureDB(); err != nil {
		log.Printf("切换数据库失败: %v", err)
		return
	}

	s.bufferMu.Lock()
	aggTrades := s.aggTradeBuffer
	depths := s.depthBuffer
	s.aggTradeBuffer = make([]*models.AggTrade, 0, s.batchSize)
	s.depthBuffer = make([]*models.DepthUpdate, 0, s.batchSize)
	s.bufferMu.Unlock()

	if len(aggTrades) == 0 && len(depths) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// 开启事务
	tx, err := s.db.Begin()
	if err != nil {
		log.Printf("开启事务失败: %v", err)
		return
	}

	// 批量写入 agg_trades
	if len(aggTrades) > 0 {
		stmt, err := tx.Prepare(`
			INSERT INTO agg_trades (event_type, event_time, symbol, agg_trade_id, price, quantity, first_trade_id, last_trade_id, trade_time, is_buyer_maker)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			tx.Rollback()
			log.Printf("准备 agg_trades 语句失败: %v", err)
			return
		}
		defer stmt.Close()

		for _, trade := range aggTrades {
			isBuyerMaker := 0
			if trade.IsBuyerMaker {
				isBuyerMaker = 1
			}
			_, err := stmt.Exec(
				trade.EventType,
				trade.EventTime,
				trade.Symbol,
				trade.AggTradeID,
				trade.Price,
				trade.Quantity,
				trade.FirstTradeID,
				trade.LastTradeID,
				trade.TradeTime,
				isBuyerMaker,
			)
			if err != nil {
				tx.Rollback()
				log.Printf("写入 agg_trade 失败: %v", err)
				return
			}
		}
	}

	// 批量写入 depth_updates
	if len(depths) > 0 {
		stmt, err := tx.Prepare(`
			INSERT INTO depth_updates (event_type, event_time, transact_time, symbol, first_update_id, last_update_id, bids, asks)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			tx.Rollback()
			log.Printf("准备 depth_updates 语句失败: %v", err)
			return
		}
		defer stmt.Close()

		for _, depth := range depths {
			bidsJSON, _ := json.Marshal(depth.Bids)
			asksJSON, _ := json.Marshal(depth.Asks)

			_, err := stmt.Exec(
				depth.EventType,
				depth.EventTime,
				depth.TransactTime,
				depth.Symbol,
				depth.FirstUpdateID,
				depth.LastUpdateID,
				string(bidsJSON),
				string(asksJSON),
			)
			if err != nil {
				tx.Rollback()
				log.Printf("写入 depth_update 失败: %v", err)
				return
			}
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("提交事务失败: %v", err)
		return
	}

	log.Printf("已写入 %d 条 agg_trades, %d 条 depth_updates", len(aggTrades), len(depths))
}

// Flush 强制刷新缓冲区（用于优雅关闭）
func (s *Storage) Flush() {
	s.flush()
}

// Close 关闭存储
func (s *Storage) Close() error {
	close(s.stopCh)
	<-s.doneCh

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/syndtr/goleveldb/leveldb"
)

// ================= Enums & Structs =================

type BlockStatus string

const (
	Pending   BlockStatus = "pending"
	Committed BlockStatus = "committed"
)

type Transaction struct {
	Key   string                 `json:"key"`
	Value map[string]interface{} `json:"value"`
	Valid bool                   `json:"valid"`
	Hash  string                 `json:"hash"`
}

type Block struct {
	BlockNumber    int           `json:"blockNumber"`
	PrevBlockHash  string        `json:"prevBlockHash"`
	Timestamp      time.Time     `json:"timestamp"`
	Txns           []Transaction `json:"txns"`
	Status         BlockStatus   `json:"status"`
	BlockHash      string        `json:"blockHash"`
	ProcessingTime time.Duration `json:"processingTime"`
}

// ============== Blockchain Methods ==============

func (b *Block) PushTransaction(db *leveldb.DB, txn Transaction) Transaction {
	// Validate version
	val, err := db.Get([]byte(txn.Key), nil)
	if err != nil {
		txn.Valid = false
		return txn
	}

	var dbEntry map[string]interface{}
	if err := json.Unmarshal(val, &dbEntry); err != nil {
		txn.Valid = false
		return txn
	}

	// Version match
	if txn.Value["ver"] == dbEntry["ver"] {
		txn.Valid = true
		// Update DB with new value and increment version
		newVer := dbEntry["ver"].(float64) + 1.0
		txn.Value["ver"] = newVer
		updated, _ := json.Marshal(txn.Value)
		if err := db.Put([]byte(txn.Key), updated, nil); err != nil {
			log.Println("DB update failed:", err)
		}
	} else {
		txn.Valid = false
	}
	return txn
}

func (b *Block) Commit() {
	b.Status = Committed
}

// =================== Utils =====================

func calculateTxnHash(txn Transaction) string {
	data, _ := json.Marshal(txn)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func calculateBlockHash(block *Block) string {
	data, _ := json.Marshal(block.Txns)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// =================== Ledger (File) =====================

var ledgerFile = "ledger.json"

func appendBlockToFile(block Block) {
	f, err := os.OpenFile(ledgerFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	if err := enc.Encode(block); err != nil {
		log.Fatal(err)
	}
}

func fetchBlockByNumber(num int) *Block {
	f, err := os.Open(ledgerFile)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	for {
		var blk Block
		if err := dec.Decode(&blk); err != nil {
			break
		}
		if blk.BlockNumber == num {
			return &blk
		}
	}
	return nil
}

func fetchAllBlocks() []Block {
	f, err := os.Open(ledgerFile)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	var blocks []Block
	dec := json.NewDecoder(f)
	for {
		var blk Block
		if err := dec.Decode(&blk); err != nil {
			break
		}
		blocks = append(blocks, blk)
	}
	return blocks
}

// =================== Main =====================

func main() {
	// Setup DB
	db, err := leveldb.OpenFile("testdb", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Insert 3 entries for demo
	for i := 1; i <= 3; i++ {
		key := "SIM" + strconv.Itoa(i)
		val := map[string]interface{}{"val": i, "ver": 1.0}
		data, _ := json.Marshal(val)
		db.Put([]byte(key), data, nil)
	}

	// Input Transactions
	inputTxns := []Transaction{
		{"SIM1", map[string]interface{}{"val": 2, "ver": 1.0}, false, ""},
		{"SIM2", map[string]interface{}{"val": 3, "ver": 1.0}, false, ""},
		{"SIM3", map[string]interface{}{"val": 4, "ver": 2.0}, false, ""},
	}

	block := Block{
		BlockNumber:   1,
		PrevBlockHash: "0xabc123",
		Timestamp:     time.Now(),
		Status:        Pending,
	}

	start := time.Now()

	// Concurrent Hashing
	var wg sync.WaitGroup
	for i := range inputTxns {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// Validate + push txn
			txn := block.PushTransaction(db, inputTxns[idx])
			txn.Hash = calculateTxnHash(txn)
			inputTxns[idx] = txn
		}(i)
	}
	wg.Wait()

	block.Txns = inputTxns
	block.BlockHash = calculateBlockHash(&block)
	block.ProcessingTime = time.Since(start)
	block.Commit()

	// Write to file (ledger)
	appendBlockToFile(block)

	// ======= Output Results =======
	fmt.Println("Block Committed:", block)
	fmt.Println("Fetch Block #1:", fetchBlockByNumber(1))
	fmt.Println("Fetch All Blocks:", fetchAllBlocks())
	fmt.Println("Block Processing Time:", block.ProcessingTime)
}

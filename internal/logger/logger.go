package logger

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	LevelInfo    = "info"
	LevelSuccess = "success"
	LevelWarning = "warning"
	LevelError   = "error"
)

const DefaultMaxCapacity = 1000

// LogEntry represents an individual log line sent to the frontend LogDrawer.
type LogEntry struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Category  string `json:"category,omitempty"`
	Target    string `json:"target,omitempty"`
	Message   string `json:"message"`
}

// LogBuffer stores a bounded list of log entries in memory.
type LogBuffer struct {
	mu       sync.RWMutex
	entries  []LogEntry
	capacity int
	seq      int64
}

func NewLogBuffer(capacity int) *LogBuffer {
	if capacity <= 0 {
		capacity = DefaultMaxCapacity
	}
	return &LogBuffer{
		entries:  make([]LogEntry, 0, capacity),
		capacity: capacity,
	}
}

func (b *LogBuffer) Add(level, category, target, message string) LogEntry {
	id := atomic.AddInt64(&b.seq, 1)
	entry := LogEntry{
		ID:        id,
		Timestamp: time.Now().Format("15:04:05.000"),
		Level:     level,
		Category:  category,
		Target:    target,
		Message:   message,
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.entries) >= b.capacity {
		b.entries = b.entries[1:]
	}
	b.entries = append(b.entries, entry)
	return entry
}

func (b *LogBuffer) GetAll() []LogEntry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	result := make([]LogEntry, len(b.entries))
	copy(result, b.entries)
	return result
}

func (b *LogBuffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = b.entries[:0]
}

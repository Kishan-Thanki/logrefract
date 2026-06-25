package engine

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"time"
)

type summaryStats struct {
	mu             sync.Mutex
	filesProcessed int
	totalLines     int
	matchCount     int
	levelCounts    map[string]int
	startTime      time.Time
	endTime        time.Time
	topCounts      map[string]int
}

type extraField struct {
	key, val []byte
	isStr    bool
}
type extraFields []extraField

func (f extraFields) Len() int           { return len(f) }
func (f extraFields) Less(i, j int) bool { return bytes.Compare(f[i].key, f[j].key) < 0 }
func (f extraFields) Swap(i, j int)      { f[i], f[j] = f[j], f[i] }

type ringBuffer struct {
	lines [][]byte
	nums  []int
	head  int
	full  bool
}

func (rb *ringBuffer) add(l []byte, n int) {
	if len(rb.lines) == 0 {
		return
	}
	cp := make([]byte, len(l))
	copy(cp, l)
	rb.lines[rb.head], rb.nums[rb.head] = cp, n
	rb.head = (rb.head + 1) % len(rb.lines)
	if rb.head == 0 {
		rb.full = true
	}
}
func (rb *ringBuffer) flush(w io.Writer, opts options, b *strings.Builder) error {
	sz := len(rb.lines)
	if sz == 0 {
		return nil
	}
	st := 0
	if rb.full {
		st = rb.head
	}
	cO := opts
	cO.filters, cO.hasFields, cO.exclusions, cO.since, cO.until = nil, nil, nil, time.Time{}, time.Time{}
	for i := 0; i < sz; i++ {
		idx := (st + i) % sz
		if rb.lines[idx] != nil {
			b.Reset()
			if formatLine(rb.lines[idx], cO, b, rb.nums[idx]) {
				_, _ = io.WriteString(w, b.String())
			}
			rb.lines[idx] = nil
		}
	}
	rb.head, rb.full = 0, false
	return nil
}

type logRecord struct {
	time, level, service, msg, traceID                []byte
	hasTime, hasLevel, hasService, hasMsg, hasTraceID bool
	extras                                            extraFields
	lineNum                                           int
}

type deduper struct {
	lastPattern string
	count       int
	mu          sync.Mutex
}

func (d *deduper) isDup(msg []byte) (bool, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := normalize(msg)
	if p == d.lastPattern {
		d.count++
		return true, d.count
	}
	oc := d.count
	d.lastPattern, d.count = p, 0
	return false, oc
}

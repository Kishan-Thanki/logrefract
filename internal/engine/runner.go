package engine

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

func openInput(path string) (io.Reader, func(), error) {
	var f *os.File
	var err error
	if path == "" || path == "-" {
		f = os.Stdin
	} else {
		f, err = os.Open(path)
		if err != nil {
			return nil, nil, err
		}
	}
	br := bufio.NewReader(f)
	pk, _ := br.Peek(2)
	if len(pk) == 2 && pk[0] == 0x1f && pk[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			if path != "" && path != "-" {
				f.Close()
			}
			return nil, nil, err
		}
		return gz, func() {
			gz.Close()
			if path != "" && path != "-" {
				f.Close()
			}
		}, nil
	}
	return br, func() {
		if path != "" && path != "-" {
			f.Close()
		}
	}, nil
}

func openOutput(path string) (io.Writer, func(), error) {
	if path == "" || path == "-" {
		if !isatty(os.Stdout) || os.Getenv("PAGER") == "cat" || contains(os.Args, "-no-pager") || contains(os.Args, "-count") {
			return os.Stdout, func() {}, nil
		}
		cmd := exec.Command("less", "-RFX")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		pw, _ := cmd.StdinPipe()
		_ = cmd.Start()
		return pw, func() { pw.Close(); _ = cmd.Wait() }, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, nil, err
	}
	return f, func() { f.Close() }, nil
}

func run(r io.Reader, w io.Writer, opts options, stats *summaryStats) (int, error) {
	if opts.follow || opts.contextBefore > 0 || opts.contextAfter > 0 || opts.jobs <= 1 {
		return sequentialRun(r, w, opts, stats)
	}
	return parallelRun(r, w, opts, stats)
}
func sequentialRun(r io.Reader, w io.Writer, opts options, stats *summaryStats) (int, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)
	mc, ln, ac, inC := 0, 0, 0, false
	var b strings.Builder
	var rb *ringBuffer
	if opts.contextBefore > 0 {
		rb = &ringBuffer{lines: make([][]byte, opts.contextBefore), nums: make([]int, opts.contextBefore)}
	}
	var rec logRecord
	rec.extras = make(extraFields, 0, 16)
	acc := 0
	d := &deduper{}
	var lastRec *logRecord
	for sc.Scan() {
		ln++
		line := sc.Bytes()
		if stats != nil {
			stats.mu.Lock()
			stats.totalLines++
			stats.mu.Unlock()
		}
		if opts.sampleRate > 0 && opts.sampleRate < 100 {
			acc += opts.sampleRate
			if acc < 100 {
				continue
			}
			acc -= 100
		}
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t' || bytes.HasPrefix(line, []byte("at "))) && lastRec != nil {
			if !opts.countOnly {
				lastRec.msg = append(lastRec.msg, '\n')
				lastRec.msg = append(lastRec.msg, line...)
			}
			continue
		}
		if lastRec != nil {
			if matchFilters(lastRec, opts) {
				mc++
				if stats != nil {
					updateStats(stats, lastRec, opts)
				}
				if !opts.countOnly {
					if !inC && mc > 1 && (opts.contextBefore > 0 || opts.contextAfter > 0) {
						_, _ = io.WriteString(w, "---\n")
					}
					if rb != nil {
						rb.flush(w, opts, &b)
					}
					b.Reset()
					formatRecord(lastRec, opts, &b)
					_, _ = io.WriteString(w, b.String())
					ac, inC = opts.contextAfter, true
				}
			}
		}
		lastRec = nil
		rec.time, rec.level, rec.service, rec.msg, rec.traceID = nil, nil, nil, nil, nil
		rec.hasTime, rec.hasLevel, rec.hasService, rec.hasMsg, rec.hasTraceID = false, false, false, false, false
		rec.extras, rec.lineNum = rec.extras[:0], ln
		js := &jsonScanner{data: line}
		pr := false
		if js.startObj() {
			extractJSON(js, opts, &rec, "")
			pr = true
		} else if extractLogfmt(line, opts, &rec) {
			pr = true
		} else if extractSyslog(line, &rec) {
			pr = true
		} else if opts.userRegex != nil && extractRegex(line, opts.userRegex, opts, &rec) {
			pr = true
		}
		if pr {
			if !rec.hasLevel && rec.hasMsg {
				for _, l := range knownLevels {
					if bytes.Contains(rec.msg, l) {
						rec.level, rec.hasLevel = l, true
						break
					}
				}
			}
			if matchFilters(&rec, opts) {
				if opts.uniq && rec.hasMsg {
					is, count := d.isDup(rec.msg)
					if is {
						continue
					} else if count > 0 {
						fmt.Fprintf(w, "%s... Repeated %d times ...%s\n", colorGray, count, colorReset)
					}
				}
				cp := rec
				lastRec = &cp
				lastRec.extras = make(extraFields, len(rec.extras))
				copy(lastRec.extras, rec.extras)
				lastRec.msg = make([]byte, len(rec.msg))
				copy(lastRec.msg, rec.msg)
				ac, inC = opts.contextAfter, true
			} else if ac > 0 && !opts.countOnly {
				cO := opts
				cO.filters, cO.hasFields, cO.exclusions, cO.since, cO.until = nil, nil, nil, time.Time{}, time.Time{}
				b.Reset()
				formatRecord(&rec, cO, &b)
				_, _ = io.WriteString(w, b.String())
				ac--
				if ac == 0 {
					inC = false
				}
			} else {
				if rb != nil {
					rb.add(line, ln)
				}
				inC = false
			}
		} else {
			mt := len(opts.filters) == 0 && len(opts.hasFields) == 0 && len(opts.exclusions) == 0 && opts.since.IsZero() && opts.until.IsZero()
			if mt {
				mc++
				if stats != nil {
					stats.mu.Lock()
					stats.matchCount++
					stats.mu.Unlock()
				}
				if !opts.countOnly {
					if !inC && mc > 1 && (opts.contextBefore > 0 || opts.contextAfter > 0) {
						_, _ = w.Write([]byte("---\n"))
					}
					if rb != nil {
						rb.flush(w, opts, &b)
					}
					if opts.showLineNumbers {
						if !opts.noColor {
							_, _ = w.Write([]byte(colorGray))
						}
						_, _ = w.Write([]byte(strconv.Itoa(ln)))
						if !opts.noColor {
							_, _ = w.Write([]byte(colorReset))
						}
						_, _ = w.Write([]byte(": "))
					}
					_, _ = w.Write(line)
					_, _ = w.Write([]byte{'\n'})
					ac, inC = opts.contextAfter, true
				}
			} else if ac > 0 && !opts.countOnly {
				if opts.showLineNumbers {
					_, _ = w.Write([]byte(strconv.Itoa(ln) + ": "))
				}
				_, _ = w.Write(line)
				_, _ = w.Write([]byte{'\n'})
				ac--
				if ac == 0 {
					inC = false
				}
			} else {
				if rb != nil {
					rb.add(line, ln)
				}
				inC = false
			}
		}
	}
	if lastRec != nil {
		if matchFilters(lastRec, opts) {
			mc++
			if stats != nil {
				updateStats(stats, lastRec, opts)
			}
			if !opts.countOnly {
				if rb != nil {
					rb.flush(w, opts, &b)
				}
				b.Reset()
				formatRecord(lastRec, opts, &b)
				_, _ = io.WriteString(w, b.String())
			}
		}
	}
	if opts.countOnly {
		_, _ = io.WriteString(w, strconv.Itoa(mc)+"\n")
	}
	return mc, sc.Err()
}

func parallelRun(r io.Reader, w io.Writer, opts options, stats *summaryStats) (int, error) {
	type task struct {
		num  int
		data []byte
	}
	type result struct {
		num     int
		out     string
		matched bool
		msg     []byte
	}
	tasks, results := make(chan task, opts.jobs*2), make(chan result, opts.jobs*2)
	var wg sync.WaitGroup
	for i := 0; i < opts.jobs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b strings.Builder
			var rec logRecord
			rec.extras = make(extraFields, 0, 16)
			for t := range tasks {
				rec.time, rec.level, rec.service, rec.msg, rec.traceID = nil, nil, nil, nil, nil
				rec.hasTime, rec.hasLevel, rec.hasService, rec.hasMsg, rec.hasTraceID = false, false, false, false, false
				rec.extras, rec.lineNum = rec.extras[:0], t.num
				js := &jsonScanner{data: t.data}
				pr := false
				if js.startObj() {
					extractJSON(js, opts, &rec, "")
					pr = true
				} else if extractLogfmt(t.data, opts, &rec) {
					pr = true
				} else if extractSyslog(t.data, &rec) {
					pr = true
				} else if opts.userRegex != nil && extractRegex(t.data, opts.userRegex, opts, &rec) {
					pr = true
				}
				if pr {
					if !rec.hasLevel && rec.hasMsg {
						for _, l := range knownLevels {
							if bytes.Contains(rec.msg, l) {
								rec.level, rec.hasLevel = l, true
								break
							}
						}
					}
					if matchFilters(&rec, opts) {
						if stats != nil {
							updateStats(stats, &rec, opts)
						}
						if !opts.countOnly {
							b.Reset()
							formatRecord(&rec, opts, &b)
							results <- result{t.num, b.String(), true, rec.msg}
						} else {
							results <- result{t.num, "", true, rec.msg}
						}
					} else {
						results <- result{t.num, "", false, nil}
					}
				} else {
					mt := len(opts.filters) == 0 && len(opts.hasFields) == 0 && len(opts.exclusions) == 0 && opts.since.IsZero() && opts.until.IsZero()
					if mt {
						if stats != nil {
							stats.mu.Lock()
							stats.matchCount++
							stats.mu.Unlock()
						}
						if !opts.countOnly {
							b.Reset()
							if opts.showLineNumbers {
								if !opts.noColor {
									b.WriteString(colorGray)
								}
								b.WriteString(strconv.Itoa(t.num))
								if !opts.noColor {
									b.WriteString(colorReset)
								}
								b.WriteString(": ")
							}
							b.Write(t.data)
							b.WriteByte('\n')
							results <- result{t.num, b.String(), true, nil}
						} else {
							results <- result{t.num, "", true, nil}
						}
					} else {
						results <- result{t.num, "", false, nil}
					}
				}
			}
		}()
	}
	done := make(chan bool)
	mc := 0
	go func() {
		next, buffer := 1, make(map[int]result)
		d := &deduper{}
		for r := range results {
			buffer[r.num] = r
			for {
				res, ok := buffer[next]
				if !ok {
					break
				}
				if res.matched {
					if opts.uniq && res.msg != nil {
						is, count := d.isDup(res.msg)
						if is {
							delete(buffer, next)
							next++
							continue
						} else if count > 0 {
							fmt.Fprintf(w, "%s... Repeated %d times ...%s\n", colorGray, count, colorReset)
						}
					}
					mc++
					if !opts.countOnly {
						_, _ = io.WriteString(w, res.out)
					}
				}
				delete(buffer, next)
				next++
			}
		}
		done <- true
	}()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)
	ln := 0
	acc := 0
	for sc.Scan() {
		ln++
		if stats != nil {
			stats.mu.Lock()
			stats.totalLines++
			stats.mu.Unlock()
		}
		if opts.sampleRate > 0 && opts.sampleRate < 100 {
			acc += opts.sampleRate
			if acc < 100 {
				continue
			}
			acc -= 100
		}
		cp := make([]byte, len(sc.Bytes()))
		copy(cp, sc.Bytes())
		tasks <- task{ln, cp}
	}
	close(tasks)
	wg.Wait()
	close(results)
	<-done
	if opts.countOnly {
		_, _ = io.WriteString(w, strconv.Itoa(mc)+"\n")
	}
	return mc, sc.Err()
}

func updateStats(stats *summaryStats, rec *logRecord, opts options) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	stats.matchCount++
	if rec.hasLevel {
		stats.levelCounts[strings.ToUpper(string(rec.level))]++
	}
	if rec.hasTime {
		if t, ok := parseRecordTime(rec.time); ok {
			if stats.startTime.IsZero() || t.Before(stats.startTime) {
				stats.startTime = t
			}
			if stats.endTime.IsZero() || t.After(stats.endTime) {
				stats.endTime = t
			}
		}
	}
	if opts.topKey != "" {
		val := ""
		switch opts.topKey {
		case "level":
			val = string(rec.level)
		case "service":
			val = string(rec.service)
		case "msg", "message":
			val = string(rec.msg)
		case "trace_id":
			val = string(rec.traceID)
		default:
			for _, e := range rec.extras {
				if string(e.key) == opts.topKey {
					val = string(e.val)
					break
				}
			}
		}
		if val != "" {
			stats.topCounts[val]++
		}
	}
}

type followReader struct {
	f    *os.File
	opts options
	stat os.FileInfo
	path string
}

func (r *followReader) Read(p []byte) (int, error) {
	for {
		n, err := r.f.Read(p)
		if n > 0 {
			return n, nil
		}
		if err == io.EOF && r.opts.follow {
			time.Sleep(100 * time.Millisecond)
			if r.path != "" && r.path != "-" {
				st, _ := os.Stat(r.path)
				if st != nil && r.stat != nil {
					if !os.SameFile(r.stat, st) {
						nf, err := os.Open(r.path)
						if err == nil {
							r.f.Close()
							r.f, r.stat = nf, st
						}
					} else if st.Size() < r.stat.Size() {
						_, _ = r.f.Seek(0, 0)
						r.stat = st
					} else {
						r.stat = st
					}
				}
			}
			continue
		}
		return n, err
	}
}

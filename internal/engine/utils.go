package engine

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func parsePositiveInt(s string) int {
	v := 0
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		v = v*10 + int(s[i]-'0')
	}
	return v
}

func parseTimeArg(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if strings.HasSuffix(s, " ago") {
		d, err := time.ParseDuration(strings.TrimSuffix(s, " ago"))
		if err == nil {
			return time.Now().Add(-d), nil
		}
		f := strings.Fields(s)
		if len(f) >= 2 {
			v, _ := strconv.Atoi(f[0])
			u := strings.ToLower(f[1])
			switch {
			case strings.HasPrefix(u, "sec"):
				return time.Now().Add(-time.Duration(v) * time.Second), nil
			case strings.HasPrefix(u, "min"):
				return time.Now().Add(-time.Duration(v) * time.Minute), nil
			case strings.HasPrefix(u, "hour"):
				return time.Now().Add(-time.Duration(v) * time.Hour), nil
			case strings.HasPrefix(u, "day"):
				return time.Now().Add(-time.Duration(v) * 24 * time.Hour), nil
			}
		}
	}
	fmts := []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"}
	for _, f := range fmts {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		if i > 2000000000 {
			return time.Unix(i/1000, (i%1000)*1000000), nil
		}
		return time.Unix(i, 0), nil
	}
	return time.Time{}, errors.New("unsupported time format")
}

func isatty(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}
func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func normalize(b []byte) string {
	var r []byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f' && i+1 < len(b) && b[i+1] >= '0' && b[i+1] <= '9') {
			if len(r) == 0 || r[len(r)-1] != '*' {
				r = append(r, '*')
			}
		} else {
			r = append(r, c)
		}
	}
	return string(r)
}

func Execute() {
	opts := parseArgs(os.Args[1:])
	out, clOut, _ := openOutput(opts.output)
	defer clOut()
	if !opts.noColor && !opts.forceColor && (!isatty(os.Stdout) || opts.output != "") {
		opts.noColor = true
	}
	ins := opts.inputs
	if len(ins) == 0 {
		ins = []string{"-"}
	}
	stats := &summaryStats{levelCounts: make(map[string]int), topCounts: make(map[string]int)}
	totalMC := 0
	for _, inPath := range ins {
		var f *os.File
		var err error
		var st os.FileInfo
		if inPath == "" || inPath == "-" {
			f = os.Stdin
		} else {
			f, err = os.Open(inPath)
			if err != nil {
				continue
			}
			st, _ = f.Stat()
		}
		stats.mu.Lock()
		stats.filesProcessed++
		stats.mu.Unlock()
		fr := &followReader{f: f, opts: opts, stat: st, path: inPath}
		br := bufio.NewReader(fr)
		pk, _ := br.Peek(2)
		var rd io.Reader = br
		if len(pk) == 2 && pk[0] == 0x1f && pk[1] == 0x8b {
			gz, err := gzip.NewReader(br)
			if err == nil {
				rd = gz
				defer gz.Close()
			}
		}
		mc, _ := run(rd, out, opts, stats)
		f.Close()
		totalMC += mc
	}
	if opts.showStats {
		fmt.Fprintf(os.Stderr, "\n%s--- LogRefract Analysis Summary ---%s\n", colorCyan, colorReset)
		fmt.Fprintf(os.Stderr, "Files: %d | Lines: %d | Matches: %d\n", stats.filesProcessed, stats.totalLines, stats.matchCount)
		if stats.totalLines > 0 {
			fmt.Fprintf(os.Stderr, "Match Rate: %.2f%%\n", float64(stats.matchCount)/float64(stats.totalLines)*100)
		}
		if len(stats.levelCounts) > 0 {
			fmt.Fprintf(os.Stderr, "Levels: ")
			ks := make([]string, 0, len(stats.levelCounts))
			for k := range stats.levelCounts {
				ks = append(ks, k)
			}
			sort.Strings(ks)
			for i, k := range ks {
				if i > 0 {
					fmt.Fprintf(os.Stderr, ", ")
				}
				fmt.Fprintf(os.Stderr, "%s(%d)", k, stats.levelCounts[k])
			}
			fmt.Fprintln(os.Stderr)
		}
		if opts.topKey != "" && len(stats.topCounts) > 0 {
			fmt.Fprintf(os.Stderr, "Top 10 Values for '%s':\n", opts.topKey)
			type pair struct {
				k string
				v int
			}
			ps := make([]pair, 0, len(stats.topCounts))
			for k, v := range stats.topCounts {
				ps = append(ps, pair{k, v})
			}
			sort.Slice(ps, func(i, j int) bool { return ps[i].v > ps[j].v })
			for i := 0; i < len(ps) && i < 10; i++ {
				fmt.Fprintf(os.Stderr, "  %d. %s (%d)\n", i+1, ps[i].k, ps[i].v)
			}
		}
		if !stats.startTime.IsZero() {
			fmt.Fprintf(os.Stderr, "Range: %s to %s\n", stats.startTime.Format(time.RFC3339), stats.endTime.Format(time.RFC3339))
		}
		fmt.Fprintf(os.Stderr, "%s---------------------------------%s\n", colorCyan, colorReset)
	}
	if totalMC == 0 && (len(opts.filters) > 0 || len(opts.hasFields) > 0 || len(opts.exclusions) > 0 || !opts.since.IsZero() || !opts.until.IsZero()) {
		os.Exit(1)
	}
}

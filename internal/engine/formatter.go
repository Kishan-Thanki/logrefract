package engine

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
)

func getColor(c string) string {
	switch strings.ToLower(c) {
	case "red":
		return colorRed
	case "green":
		return colorGreen
	case "yellow":
		return colorYellow
	case "blue":
		return colorBlue
	case "magenta":
		return colorMagenta
	case "cyan":
		return colorCyan
	case "white":
		return colorWhite
	case "gray", "grey":
		return colorGray
	default:
		return colorYellow
	}
}

func formatRecord(rec *logRecord, opts options, b *strings.Builder) {
	if opts.jsonOutput {
		indent := ""
		if opts.pretty {
			indent = "  "
		}
		b.WriteString("{")
		if opts.pretty {
			b.WriteString("\n")
		}
		first := true
		w := func(k string, v []byte, s bool) {
			if !first {
				b.WriteString(",")
				if opts.pretty {
					b.WriteString("\n")
				}
			}
			first = false
			if opts.pretty {
				b.WriteString(indent)
			}
			if !opts.noColor {
				b.WriteString(colorCyan)
			}
			b.WriteByte('"')
			b.WriteString(k)
			b.WriteByte('"')
			if !opts.noColor {
				b.WriteString(colorReset)
			}
			b.WriteString(":")
			if opts.pretty {
				b.WriteString(" ")
			}
			if s {
				if !opts.noColor {
					b.WriteString(colorGreen)
				}
				b.WriteString("\"")
				b.Write(v)
				b.WriteString("\"")
				if !opts.noColor {
					b.WriteString(colorReset)
				}
			} else {
				if len(v) == 0 {
					if !opts.noColor {
						b.WriteString(colorGray)
					}
					b.WriteString("null")
					if !opts.noColor {
						b.WriteString(colorReset)
					}
				} else {
					if !opts.noColor {
						b.WriteString(colorYellow)
					}
					b.Write(v)
					if !opts.noColor {
						b.WriteString(colorReset)
					}
				}
			}
		}
		if len(opts.selection) > 0 {
			for _, s := range opts.selection {
				switch s {
				case "time":
					if rec.hasTime {
						w("time", rec.time, true)
					}
				case "level":
					if rec.hasLevel {
						w("level", rec.level, true)
					}
				case "service":
					if rec.hasService {
						w("service", rec.service, true)
					}
				case "msg", "message":
					if rec.hasMsg {
						w("msg", rec.msg, true)
					}
				case "trace_id":
					if rec.hasTraceID {
						w("trace_id", rec.traceID, true)
					}
				default:
					for _, e := range rec.extras {
						if string(e.key) == s {
							w(s, e.val, e.isStr)
							break
						}
					}
				}
			}
		} else {
			if rec.hasTime {
				w("time", rec.time, true)
			}
			if rec.hasLevel {
				w("level", rec.level, true)
			}
			if rec.hasService {
				w("service", rec.service, true)
			}
			if rec.hasMsg {
				w("msg", rec.msg, true)
			}
			if rec.hasTraceID {
				w("trace_id", rec.traceID, true)
			}
			for _, e := range rec.extras {
				w(string(e.key), e.val, e.isStr)
			}
		}
		if opts.pretty {
			b.WriteString("\n")
		}
		b.WriteString("}\n")
		return
	}
	if opts.showLineNumbers {
		if !opts.noColor {
			b.WriteString(colorGray)
		}
		b.WriteString(strconv.Itoa(rec.lineNum))
		if !opts.noColor {
			b.WriteString(colorReset)
		}
		b.WriteString(": ")
	}
	if len(opts.selection) > 0 {
		for i, s := range opts.selection {
			if i > 0 {
				b.WriteString(" | ")
			}
			fd := false
			switch s {
			case "time":
				if rec.hasTime {
					b.Write(rec.time)
					fd = true
				}
			case "level":
				if rec.hasLevel {
					b.Write(rec.level)
					fd = true
				}
			case "service":
				if rec.hasService {
					b.Write(rec.service)
					fd = true
				}
			case "msg", "message":
				if rec.hasMsg {
					writeHighlighted(b, rec.msg, opts.highlights, opts.noColor)
					fd = true
				}
			case "trace_id":
				if rec.hasTraceID {
					writeHighlighted(b, rec.traceID, opts.highlights, opts.noColor)
					fd = true
				}
			default:
				for _, e := range rec.extras {
					if string(e.key) == s {
						writeHighlighted(b, e.val, opts.highlights, opts.noColor)
						fd = true
						break
					}
				}
			}
			if !fd {
				b.WriteString("-")
			}
		}
		b.WriteByte('\n')
		return
	}
	if rec.hasTime {
		if !opts.noColor {
			b.WriteString(colorGray)
		}
		b.Write(rec.time)
		if !opts.noColor {
			b.WriteString(colorReset)
		}
		b.WriteString(" | ")
	}
	if !opts.noColor && len(rec.level) > 0 {
		switch rec.level[0] | 0x20 {
		case 'e', 'f', 'p':
			b.WriteString(colorRed)
		case 'w':
			b.WriteString(colorYellow)
		case 'i':
			b.WriteString(colorBlue)
		case 'd':
			b.WriteString(colorGray)
		}
	}
	b.WriteString("[")
	b.Write(rec.level)
	b.WriteString("]")
	if !opts.noColor {
		b.WriteString(colorReset)
	}
	if rec.hasService {
		b.WriteString(" ")
		b.Write(rec.service)
	}
	b.WriteString(" | ")
	if rec.hasTraceID {
		writeHighlighted(b, rec.traceID, opts.highlights, opts.noColor)
	}
	b.WriteString(" | ")
	writeHighlighted(b, rec.msg, opts.highlights, opts.noColor)
	sort.Sort(rec.extras)
	for _, e := range rec.extras {
		b.WriteString(" | ")
		if !opts.noColor {
			b.WriteString(colorGreen)
		}
		b.Write(e.key)
		if !opts.noColor {
			b.WriteString(colorReset)
		}
		b.WriteString("=")
		if opts.pretty && len(e.val) > 0 && (e.val[0] == '{' || e.val[0] == '[') {
			inStr := false
			indent := 0
			writeInd := func() {
				for i := 0; i < indent; i++ {
					b.WriteString("  ")
				}
			}
			for j := 0; j < len(e.val); j++ {
				c := e.val[j]
				if c == '"' {
					es := 0
					for p := j - 1; p >= 0 && e.val[p] == '\\'; p-- {
						es++
					}
					if es%2 == 0 {
						inStr = !inStr
					}
				}
				if !inStr {
					switch c {
					case '{', '[':
						b.WriteByte(c)
						b.WriteByte('\n')
						indent++
						writeInd()
					case '}', ']':
						b.WriteByte('\n')
						indent--
						writeInd()
						b.WriteByte(c)
					case ',':
						b.WriteByte(c)
						b.WriteByte('\n')
						writeInd()
					case ':':
						b.WriteString(": ")
					case ' ', '\t', '\n', '\r':
						continue
					default:
						b.WriteByte(c)
					}
				} else {
					b.WriteByte(c)
				}
			}
		} else {
			writeHighlighted(b, e.val, opts.highlights, opts.noColor)
		}
	}
	b.WriteByte('\n')
}

func writeHighlighted(b *strings.Builder, v []byte, rs []highlightRule, noC bool) {
	if noC || len(rs) == 0 {
		b.Write(v)
		return
	}
	r := v
	for _, rl := range rs {
		r = rl.reg.ReplaceAllFunc(r, func(m []byte) []byte { return []byte(rl.color + string(m) + colorReset) })
	}
	b.Write(r)
}
func formatLine(line []byte, opts options, b *strings.Builder, ln int) bool {
	var rec logRecord
	rec.extras, rec.lineNum = make(extraFields, 0, 16), ln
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
	if !pr {
		if len(opts.filters) > 0 || len(opts.hasFields) > 0 || len(opts.exclusions) > 0 || !opts.since.IsZero() || !opts.until.IsZero() {
			return false
		}
		if opts.showLineNumbers {
			if !opts.noColor {
				b.WriteString(colorGray)
			}
			b.WriteString(strconv.Itoa(ln))
			if !opts.noColor {
				b.WriteString(colorReset)
			}
			b.WriteString(": ")
		}
		b.Write(line)
		b.WriteByte('\n')
		return true
	}
	if !rec.hasLevel && rec.hasMsg {
		for _, l := range knownLevels {
			if bytes.Contains(rec.msg, l) {
				rec.level, rec.hasLevel = l, true
				break
			}
		}
	}
	if !matchFilters(&rec, opts) {
		return false
	}
	formatRecord(&rec, opts, b)
	return true
}

package engine

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

func matchFilters(rec *logRecord, opts options) bool {
	if !opts.since.IsZero() || !opts.until.IsZero() {
		if rec.hasTime {
			if t, ok := parseRecordTime(rec.time); ok {
				if (!opts.since.IsZero() && t.Before(opts.since)) || (!opts.until.IsZero() && t.After(opts.until)) {
					return false
				}
			}
		} else {
			return false
		}
	}
	for _, hf := range opts.hasFields {
		fd := (bytes.Equal(hf, keyTime) && rec.hasTime) || (bytes.Equal(hf, keyLevel) && rec.hasLevel) || (bytes.Equal(hf, keyService) && rec.hasService) || (bytes.Equal(hf, keyMsg) && rec.hasMsg) || (bytes.Equal(hf, keyTraceID) && rec.hasTraceID)
		if !fd {
			for _, e := range rec.extras {
				if bytes.Equal(e.key, hf) {
					fd = true
					break
				}
			}
		}
		if !fd {
			return false
		}
	}
	for _, fe := range opts.filters {
		fd := false
		if fe.key == "time" && rec.hasTime {
			fd = matchAnyCond(rec.time, fe.conds)
		} else if fe.key == "level" && rec.hasLevel {
			fd = matchAnyCond(rec.level, fe.conds)
		} else if fe.key == "service" && rec.hasService {
			fd = matchAnyCond(rec.service, fe.conds)
		} else if fe.key == "msg" && rec.hasMsg {
			fd = matchAnyCond(rec.msg, fe.conds)
		} else if fe.key == "trace_id" && rec.hasTraceID {
			fd = matchAnyCond(rec.traceID, fe.conds)
		}
		if !fd {
			for _, e := range rec.extras {
				if bytes.Equal(e.key, fe.keyBytes) {
					fd = matchAnyCond(e.val, fe.conds)
					break
				}
			}
		}
		if !fd {
			return false
		}
	}
	for _, fe := range opts.exclusions {
		ex := false
		if fe.key == "time" && rec.hasTime {
			ex = matchAnyCond(rec.time, fe.conds)
		} else if fe.key == "level" && rec.hasLevel {
			ex = matchAnyCond(rec.level, fe.conds)
		} else if fe.key == "service" && rec.hasService {
			ex = matchAnyCond(rec.service, fe.conds)
		} else if fe.key == "msg" && rec.hasMsg {
			ex = matchAnyCond(rec.msg, fe.conds)
		} else if fe.key == "trace_id" && rec.hasTraceID {
			ex = matchAnyCond(rec.traceID, fe.conds)
		}
		if !ex {
			for _, e := range rec.extras {
				if bytes.Equal(e.key, fe.keyBytes) {
					ex = matchAnyCond(e.val, fe.conds)
					break
				}
			}
		}
		if ex {
			return false
		}
	}
	return true
}

func parseRecordTime(v []byte) (time.Time, bool) {
	s := string(v)
	if s == "" {
		return time.Time{}, false
	}
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05.999Z07:00", "2006-01-02 15:04:05", time.RFC3339Nano, "Jan 2 15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			if strings.HasSuffix(f, "15:04:05") && !strings.Contains(f, "2006") {
				return t.AddDate(time.Now().Year(), 0, 0), true
			}
			return t, true
		}
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		if i > 2000000000 {
			return time.Unix(i/1000, (i%1000)*1000000), true
		}
		return time.Unix(i, 0), true
	}
	return time.Time{}, false
}

func matchAnyCond(act []byte, cs []filterCond) bool {
	for _, c := range cs {
		if c.op == cmpEq {
			if bytes.Equal(act, c.val) {
				return true
			}
			continue
		}
		tgt, neg, st := int64(0), false, 0
		if len(c.val) > 0 && c.val[0] == '-' {
			neg = true
			st = 1
		}
		for i := st; i < len(c.val); i++ {
			if c.val[i] < '0' || c.val[i] > '9' {
				goto next
			}
			tgt = tgt*10 + int64(c.val[i]-'0')
		}
		if neg {
			tgt = -tgt
		}
		{
			av, aneg, hasD := int64(0), false, false
			for j := 0; j < len(act); j++ {
				if act[j] == '-' && !hasD {
					aneg = true
					continue
				}
				if act[j] >= '0' && act[j] <= '9' {
					av = av*10 + int64(act[j]-'0')
					hasD = true
				} else if hasD {
					break
				}
			}
			if hasD {
				if aneg {
					av = -av
				}
				switch c.op {
				case cmpGT:
					if av > tgt {
						return true
					}
				case cmpLT:
					if av < tgt {
						return true
					}
				case cmpGTE:
					if av >= tgt {
						return true
					}
				case cmpLTE:
					if av <= tgt {
						return true
					}
				}
			}
		}
	next:
	}
	return false
}

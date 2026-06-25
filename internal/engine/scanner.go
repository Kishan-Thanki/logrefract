package engine

import (
	"bytes"
	"regexp"
)

type jsonScanner struct {
	data []byte
	pos  int
}

func (s *jsonScanner) skipWS() {
	for s.pos < len(s.data) && s.data[s.pos] <= ' ' {
		s.pos++
	}
}
func (s *jsonScanner) startObj() bool {
	idx := bytes.IndexByte(s.data[s.pos:], '{')
	if idx == -1 {
		return false
	}
	s.pos += idx + 1
	return true
}
func (s *jsonScanner) readStr() ([]byte, bool) {
	if s.pos >= len(s.data) || s.data[s.pos] != '"' {
		return nil, false
	}
	s.pos++
	st := s.pos
	for s.pos < len(s.data) {
		if s.data[s.pos] == '"' {
			es := 0
			for p := s.pos - 1; p >= 0 && s.data[p] == '\\'; p-- {
				es++
			}
			if es%2 == 0 {
				r := s.data[st:s.pos]
				s.pos++
				return r, true
			}
		}
		s.pos++
	}
	return nil, false
}
func (s *jsonScanner) readVal() ([]byte, bool, bool) {
	if s.pos >= len(s.data) {
		return nil, false, false
	}
	c := s.data[s.pos]
	if c == '"' {
		v, ok := s.readStr()
		return v, true, ok
	}
	st := s.pos
	dp, inStr := 0, false
	switch c {
	case '{', '[':
		cl := byte('}')
		if c == '[' {
			cl = ']'
		}
		for s.pos < len(s.data) {
			cc := s.data[s.pos]
			if cc == '"' {
				es := 0
				for p := s.pos - 1; p >= 0 && s.data[p] == '\\'; p-- {
					es++
				}
				if es%2 == 0 {
					inStr = !inStr
				}
			} else if !inStr {
				switch cc {
				case c:
					dp++
				case cl:
					dp--
					if dp == 0 {
						s.pos++
						return s.data[st:s.pos], false, true
					}
				}
			}
			s.pos++
		}
	default:
		for s.pos < len(s.data) && s.data[s.pos] != ',' && s.data[s.pos] != '}' && s.data[s.pos] != ']' && s.data[s.pos] > ' ' {
			s.pos++
		}
		return s.data[st:s.pos], false, true
	}
	return nil, false, false
}
func (s *jsonScanner) next() ([]byte, []byte, bool, bool) {
	for {
		s.skipWS()
		if s.pos >= len(s.data) || s.data[s.pos] == '}' {
			return nil, nil, false, false
		}
		if s.data[s.pos] == ',' {
			s.pos++
			continue
		}
		break
	}
	k, ok := s.readStr()
	if !ok {
		return nil, nil, false, false
	}
	s.skipWS()
	if s.pos >= len(s.data) || s.data[s.pos] != ':' {
		return nil, nil, false, false
	}
	s.pos++
	s.skipWS()
	v, isStr, ok := s.readVal()
	return k, v, isStr, ok
}

func mapField(k, v []byte, opts options, rec *logRecord) ([]byte, bool) {
	mv := v
	if opts.maskEmails && bytes.Contains(mv, []byte("@")) {
		mv = reEmail.ReplaceAll(mv, []byte("[MASKED_EMAIL]"))
	}
	if opts.maskIPs {
		mv = reIP.ReplaceAll(mv, []byte("[MASKED_IP]"))
	}
	var bT, bL, bS, bM []byte
	if x, ok := opts.fieldMap["time"]; ok {
		bT = []byte(x)
	}
	if x, ok := opts.fieldMap["level"]; ok {
		bL = []byte(x)
	}
	if x, ok := opts.fieldMap["service"]; ok {
		bS = []byte(x)
	}
	if x, ok := opts.fieldMap["msg"]; ok {
		bM = []byte(x)
	}
	if bytes.Equal(k, keyTime) || bytes.Equal(k, bT) {
		rec.time, rec.hasTime = mv, true
		return mv, true
	}
	if bytes.Equal(k, keyLevel) || bytes.Equal(k, bL) {
		rec.level, rec.hasLevel = mv, true
		return mv, true
	}
	if bytes.Equal(k, keyService) || bytes.Equal(k, bS) {
		rec.service, rec.hasService = mv, true
		return mv, true
	}
	if bytes.Equal(k, keyMsg) || bytes.Equal(k, keyMessage) || bytes.Equal(k, bM) {
		if !rec.hasMsg {
			rec.msg, rec.hasMsg = mv, true
		}
		return mv, true
	}
	if bytes.Equal(k, keyTraceID) {
		rec.traceID, rec.hasTraceID = mv, true
		return mv, true
	}
	return mv, false
}

func extractJSON(s *jsonScanner, opts options, rec *logRecord, pref string) {
	for {
		k, v, isStr, ok := s.next()
		if !ok {
			break
		}
		fk := k
		if pref != "" {
			fk = []byte(pref + "." + string(k))
		}
		mv, mapped := mapField(fk, v, opts, rec)
		if !mapped {
			if !isStr && len(mv) > 0 && mv[0] == '{' {
				in := &jsonScanner{data: mv}
				if in.startObj() {
					extractJSON(in, opts, rec, string(fk))
				}
			}
			rec.extras = append(rec.extras, extraField{fk, mv, isStr})
		}
	}
}

func extractLogfmt(line []byte, opts options, rec *logRecord) bool {
	p, found := 0, false
	for p < len(line) {
		for p < len(line) && line[p] <= ' ' {
			p++
		}
		if p >= len(line) {
			break
		}
		st := p
		for p < len(line) && line[p] != '=' && line[p] > ' ' {
			p++
		}
		if p >= len(line) || line[p] != '=' {
			break
		}
		k := line[st:p]
		p++
		var v []byte
		isStr := false
		if p < len(line) && line[p] == '"' {
			isStr = true
			p++
			st = p
			for p < len(line) {
				if line[p] == '"' {
					es := 0
					for x := p - 1; x >= st && line[x] == '\\'; x-- {
						es++
					}
					if es%2 == 0 {
						break
					}
				}
				p++
			}
			v = line[st:p]
			if p < len(line) {
				p++
			}
		} else {
			st = p
			for p < len(line) && line[p] > ' ' {
				p++
			}
			v = line[st:p]
		}
		mv, mapped := mapField(k, v, opts, rec)
		if !mapped {
			rec.extras = append(rec.extras, extraField{k, mv, isStr})
		}
		found = true
	}
	return found
}

func extractRegex(line []byte, reg *regexp.Regexp, opts options, rec *logRecord) bool {
	m := reg.FindSubmatch(line)
	if m == nil {
		return false
	}
	ns := reg.SubexpNames()
	for i, n := range ns {
		if i == 0 || n == "" {
			continue
		}
		v := m[i]
		mv, mapped := mapField([]byte(n), v, opts, rec)
		if !mapped {
			rec.extras = append(rec.extras, extraField{[]byte(n), mv, true})
		}
	}
	return true
}

func extractSyslog(line []byte, rec *logRecord) bool {
	m := reSyslog.FindSubmatch(line)
	if m == nil {
		return false
	}
	rec.time, rec.hasTime = m[1], true
	rec.service, rec.hasService = m[3], true
	rec.msg, rec.hasMsg = m[5], true
	return true
}

package engine

import "regexp"

var version = "1.0.0"

const (
	colorReset   = "\033[0m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorYellow  = "\033[33m"
	colorBlue    = "\033[34m"
	colorMagenta = "\033[35m"
	colorCyan    = "\033[36m"
	colorWhite   = "\033[37m"
	colorGray    = "\033[90m"
)

const (
	cmpEq byte = iota
	cmpGT
	cmpLT
	cmpGTE
	cmpLTE
)

var (
	keyTime    = []byte("time")
	keyLevel   = []byte("level")
	keyService = []byte("service")
	keyMsg     = []byte("msg")
	keyMessage = []byte("message")
	keyTraceID = []byte("trace_id")
)

var (
	reEmail  = regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	reIP     = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	reSyslog = regexp.MustCompile(`^([A-Z][a-z]{2}\s+\d+\s\d{2}:\d{2}:\d{2})\s+([^\s]+)\s+([^\[\s:]+)(?:\[(\d+)\])?:\s*(.*)$`)
)

var knownLevels = [][]byte{[]byte("ERROR"), []byte("WARN"), []byte("INFO"), []byte("DEBUG"), []byte("FATAL"), []byte("SEVERE")}

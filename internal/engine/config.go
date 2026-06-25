package engine

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type filterCond struct {
	op  byte
	val []byte
}

type filterEntry struct {
	key      string
	keyBytes []byte
	conds    []filterCond
}

type highlightRule struct {
	reg   *regexp.Regexp
	color string
}

type options struct {
	noColor         bool
	forceColor      bool
	pretty          bool
	filters         []filterEntry
	exclusions      []filterEntry
	hasFields       [][]byte
	fieldMap        map[string]string
	sampleRate      int
	contextBefore   int
	contextAfter    int
	highlights      []highlightRule
	inputs          []string
	output          string
	countOnly       bool
	since           time.Time
	until           time.Time
	selection       []string
	showLineNumbers bool
	jsonOutput      bool
	showStats       bool
	userRegex       *regexp.Regexp
	follow          bool
	topKey          string
	jobs            int
	noPager         bool
	uniq            bool
	profile         string
	maskEmails      bool
	maskIPs         bool
}

func parseFilterSpec(spec string) (key string, conds []filterCond, ok bool) {
	for i := 0; i < len(spec); i++ {
		if c := spec[i]; c == '=' || c == '>' || c == '<' {
			key = spec[:i]
			op, valStart := cmpEq, i+1
			switch c {
			case '>':
				op = cmpGT
				if i+1 < len(spec) && spec[i+1] == '=' {
					op = cmpGTE
					valStart = i + 2
				}
			case '<':
				op = cmpLT
				if i+1 < len(spec) && spec[i+1] == '=' {
					op = cmpLTE
					valStart = i + 2
				}
			}
			for _, p := range strings.Split(spec[valStart:], ",") {
				cop, cv := op, p
				if len(p) > 0 {
					switch p[0] {
					case '=':
						cop, cv = cmpEq, p[1:]
					case '>':
						if len(p) > 1 && p[1] == '=' {
							cop, cv = cmpGTE, p[2:]
						} else {
							cop, cv = cmpGT, p[1:]
						}
					case '<':
						if len(p) > 1 && p[1] == '=' {
							cop, cv = cmpLTE, p[2:]
						} else {
							cop, cv = cmpLT, p[1:]
						}
					}
				}
				conds = append(conds, filterCond{op: cop, val: []byte(cv)})
			}
			return key, conds, true
		}
	}
	return "", nil, false
}

func printHelp() {
	fmt.Fprintf(os.Stdout, "logrefract v%s - The Universal Log Analyzer\n\n", version)
	fmt.Println("Usage: logrefract [files...] [flags]")
	fmt.Println("\nCore Flags:")
	fmt.Println("  -filter k=v        Include lines matching key=value (supports <, >, <=, >=)")
	fmt.Println("  -exclude k=v       Exclude lines matching key=value")
	fmt.Println("  -mask email,ip     Anonymize PII fields on-the-fly")
	fmt.Println("  -uniq              Semantic deduplication (collapses noise)")
	fmt.Println("  -top <key>         Perform frequency analysis on a specific field")
	fmt.Println("  -f, --follow       Follow (tail) input files in real-time")
	fmt.Println("\nOutput Modifiers:")
	fmt.Println("  -json              Output records as chromatic JSON")
	fmt.Println("  -pretty            Indent nested JSON objects in fields")
	fmt.Println("  -n                 Prefix lines with their original line numbers")
	fmt.Println("  -select k1,k2      Only display specified fields")
	fmt.Println("  -highlight p:color Highlight pattern with specific color")
	fmt.Println("\nEngine Flags:")
	fmt.Println("  -j <N>             Number of parallel workers (default: NumCPU)")
	fmt.Println("  -profile <name>    Load a named profile from ~/.logrefract.conf")
	fmt.Println("  -stats             Show comprehensive analysis summary at exit")
	fmt.Println("  -no-pager          Disable interactive pager (less)")
	fmt.Println("  -completion <sh>   Generate shell completion script (bash/zsh)")
	fmt.Println("\nVersion: " + version + " | Build: " + runtime.Version())
}

func parseArgs(args []string) options {
	opts := options{fieldMap: make(map[string]string), jobs: runtime.NumCPU()}
	addCond := func(isExclude bool, spec, flagName string) {
		k, cs, ok := parseFilterSpec(spec)
		if !ok || k == "" {
			fmt.Fprintf(os.Stderr, "error: %s expects k=v (got %s)\n", flagName, spec)
			os.Exit(1)
		}
		target := &opts.filters
		if isExclude {
			target = &opts.exclusions
		}
		found := false
		for i := range *target {
			if (*target)[i].key == k {
				(*target)[i].conds = append((*target)[i].conds, cs...)
				found = true
				break
			}
		}
		if !found {
			*target = append(*target, filterEntry{key: k, keyBytes: []byte(k), conds: cs})
		}
	}
	processArg := func(arg string, next func() string) bool {
		switch arg {
		case "-no-color", "--no-color":
			opts.noColor = true
			return true
		case "-color", "--color":
			opts.forceColor = true
			return true
		case "-pretty", "--pretty":
			opts.pretty = true
			return true
		case "-json", "--json":
			opts.jsonOutput = true
			return true
		case "-stats", "--stats":
			opts.showStats = true
			return true
		case "-n":
			opts.showLineNumbers = true
			return true
		case "-f", "--follow":
			opts.follow = true
			return true
		case "-uniq", "--uniq":
			opts.uniq = true
			return true
		case "-no-pager", "--no-pager":
			opts.noPager = true
			return true
		case "-mask":
			if v := next(); v != "" {
				for _, p := range strings.Split(v, ",") {
					switch strings.TrimSpace(p) {
					case "email":
						opts.maskEmails = true
					case "ip":
						opts.maskIPs = true
					}
				}
			}
			return true
		case "-j":
			if v := next(); v != "" {
				opts.jobs = parsePositiveInt(v)
			}
			return true
		case "-v", "-version", "--version":
			fmt.Println("logrefract v" + version)
			os.Exit(0)
		case "-input", "--input":
			if v := next(); v != "" {
				opts.inputs = append(opts.inputs, v)
			}
			return true
		case "-output", "--output":
			if v := next(); v != "" {
				opts.output = v
			}
			return true
		case "-filter", "--filter":
			if v := next(); v != "" {
				addCond(false, v, "-filter")
			}
			return true
		case "-exclude", "--exclude":
			if v := next(); v != "" {
				addCond(true, v, "-exclude")
			}
			return true
		case "-has", "--has":
			if v := next(); v != "" {
				opts.hasFields = append(opts.hasFields, []byte(v))
			}
			return true
		case "-select", "--select":
			if v := next(); v != "" {
				opts.selection = strings.Split(v, ",")
			}
			return true
		case "-top", "--top":
			if v := next(); v != "" {
				opts.topKey = v
				opts.showStats = true
			}
			return true
		case "-since", "--since":
			if v := next(); v != "" {
				t, _ := parseTimeArg(v)
				opts.since = t
			}
			return true
		case "-until", "--until":
			if v := next(); v != "" {
				t, _ := parseTimeArg(v)
				opts.until = t
			}
			return true
		case "-map", "--map":
			if v := next(); v != "" {
				if idx := strings.Index(v, "="); idx > 0 {
					opts.fieldMap[v[:idx]] = v[idx+1:]
				}
			}
			return true
		case "-regex", "--regex":
			if v := next(); v != "" {
				r, _ := regexp.Compile(v)
				opts.userRegex = r
			}
			return true
		case "-C":
			if v := next(); v != "" {
				i := parsePositiveInt(v)
				opts.contextBefore, opts.contextAfter = i, i
			}
			return true
		case "-count", "--count":
			opts.countOnly = true
			return true
		case "-profile", "--profile":
			if v := next(); v != "" {
				opts.profile = v
			}
			return true
		case "-highlight", "--highlight":
			if v := next(); v != "" {
				s, p, c := v, v, colorYellow
				if idx := strings.LastIndex(s, ":"); idx > 0 {
					c = getColor(s[idx+1:])
					p = s[:idx]
				}
				r, err := regexp.Compile(p)
				if err == nil {
					opts.highlights = append(opts.highlights, highlightRule{r, c})
				}
			}
			return true
		case "-completion", "--completion":
			if v := next(); v != "" {
				handleCompletion(v)
			}
			return true
		case "-h", "--help":
			printHelp()
			os.Exit(0)
		}
		return false
	}
	loadConfig("", processArg)
	for i := 0; i < len(args); i++ {
		if (args[i] == "-profile" || args[i] == "--profile") && i+1 < len(args) {
			loadConfig(args[i+1], processArg)
			break
		}
	}
	for i := 0; i < len(args); i++ {
		if !processArg(args[i], func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}) {
			if strings.HasPrefix(args[i], "-") {
				os.Exit(2)
			}
			opts.inputs = append(opts.inputs, args[i])
		}
	}
	return opts
}

func loadConfig(profile string, process func(string, func() string) bool) {
	paths := []string{".logrefract.conf"}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".logrefract.conf"))
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		inProf, found := profile == "", false
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
				inProf = l[1:len(l)-1] == profile
				if inProf {
					found = true
				}
				continue
			}
			if inProf {
				kv := strings.SplitN(l, "=", 2)
				k, v := "-"+strings.TrimSpace(kv[0]), ""
				if len(kv) > 1 {
					v = strings.TrimSpace(kv[1])
				}
				process(k, func() string { return v })
			}
		}
		_ = sc.Err()
		if found {
			break
		}
	}
}

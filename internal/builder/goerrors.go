package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// generatedFile is the file godec writes into the wrapper directory.
const generatedFile = "gode_gen.go"

var goErrorLineRE = regexp.MustCompile(`^(?:\./)?([^\s:]+\.go):(\d+):(\d+): (.+)$`)

var undefinedNameRE = regexp.MustCompile(`^undefined: ([A-Za-z_][A-Za-z0-9_.]*)`)

// GoBuildError reports that the Go generated from the user's TypeScript does
// not compile. It names TypeScript locations where they can be recovered.
type GoBuildError struct {
	Problems []GoProblem
	Raw      string
}

// GoProblem is one compiler error from the generated Go.
type GoProblem struct {
	TSFile  string // display path of the TypeScript file, empty when unknown
	TSLine  int
	TSCol   int
	Snippet string // the TypeScript text the error points at, when found
	Message string // the Go compiler message
	GoFile  string
	GoLine  int
	GoText  string // the offending generated Go line
}

func (e *GoBuildError) Error() string {
	var b strings.Builder
	b.WriteString("generated Go does not compile: the TypeScript uses something godec does not support yet")
	if len(e.Problems) == 0 {
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(e.Raw))
		return b.String()
	}
	for _, p := range e.Problems {
		b.WriteString("\n")
		if p.TSFile != "" {
			fmt.Fprintf(&b, "%s:%d:%d GODE_CODEGEN_002 error: %s", p.TSFile, p.TSLine, p.TSCol, p.Message)
		} else {
			fmt.Fprintf(&b, "%s:%d GODE_CODEGEN_002 error: %s", p.GoFile, p.GoLine, p.Message)
		}
		if p.GoText != "" {
			fmt.Fprintf(&b, "\n    generated Go: %s", p.GoText)
		}
	}
	return b.String()
}

// mapGoBuildErrors turns `go build` output for the wrapper directory into a
// GoBuildError. TypeScript sources are searched in srcDir and reported with
// paths under displayDir, the directory the user knows.
func mapGoBuildErrors(output, wrapperDir, srcDir, displayDir string) *GoBuildError {
	result := &GoBuildError{Raw: output}
	sources := loadTSSources(srcDir)
	goFiles := map[string][]string{}
	for _, line := range strings.Split(output, "\n") {
		match := goErrorLineRE.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		goFile := match[1]
		goLine, _ := strconv.Atoi(match[2])
		goCol, _ := strconv.Atoi(match[3])
		problem := GoProblem{Message: match[4], GoFile: goFile, GoLine: goLine}
		lines, ok := goFiles[goFile]
		if !ok {
			data, _ := os.ReadFile(filepath.Join(wrapperDir, goFile))
			lines = strings.Split(string(data), "\n")
			goFiles[goFile] = lines
		}
		if goLine >= 1 && goLine <= len(lines) {
			problem.GoText = strings.TrimSpace(lines[goLine-1])
			if goFile == generatedFile {
				if snippet, offset := errorSnippet(lines[goLine-1], goCol, problem.Message); snippet != "" {
					if loc, ok := findInSources(sources, snippet); ok {
						problem.TSFile = displayPath(displayDir, loc.rel)
						problem.TSLine, problem.TSCol, problem.Snippet = loc.line, loc.col+offset, loc.text
					}
				}
			}
		}
		result.Problems = append(result.Problems, problem)
	}
	return result
}

// errorSnippet extracts the expression the Go error points at: the whole
// dotted identifier chain around col (Go reports a missing method at the
// method name, so the receiver is included to make the search specific), or
// the name in an "undefined: X" message. offset is the distance from the start
// of the snippet to the column Go reported.
func errorSnippet(goLine string, col int, message string) (string, int) {
	if match := undefinedNameRE.FindStringSubmatch(message); match != nil {
		return match[1], 0
	}
	pos := col - 1
	if pos < 0 || pos >= len(goLine) {
		return "", 0
	}
	start := pos
	for start > 0 && (isIdentByte(goLine[start-1]) || goLine[start-1] == '.') {
		start--
	}
	end := pos
	for end < len(goLine) && (isIdentByte(goLine[end]) || goLine[end] == '.') {
		end++
	}
	snippet := strings.Trim(goLine[start:end], ".")
	if snippet == "" {
		return "", 0
	}
	return snippet, pos - strings.Index(goLine[start:end], snippet) - start
}

func isIdentByte(ch byte) bool {
	return ch == '_' || ch == '$' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}

type tsSource struct {
	rel   string
	lines []string
}

type tsLocation struct {
	rel       string
	line, col int
	text      string
}

func loadTSSources(srcDir string) []tsSource {
	var sources []tsSource
	_ = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") || d.Name() == "gode_prelude.ts" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			rel = filepath.Base(path)
		}
		sources = append(sources, tsSource{rel: rel, lines: strings.Split(string(data), "\n")})
		return nil
	})
	sort.Slice(sources, func(i, j int) bool { return sources[i].rel < sources[j].rel })
	return sources
}

// findInSources locates snippet as a whole word in the TypeScript sources.
// godec exports names (getUser becomes GetUser), so a case-insensitive match
// is tried when the exact text is not found.
func findInSources(sources []tsSource, snippet string) (tsLocation, bool) {
	for _, fold := range []bool{false, true} {
		for _, src := range sources {
			for i, line := range src.lines {
				hay, needle := line, snippet
				if fold {
					hay, needle = strings.ToLower(line), strings.ToLower(snippet)
				}
				for from := 0; ; {
					idx := strings.Index(hay[from:], needle)
					if idx < 0 {
						break
					}
					idx += from
					before := idx == 0 || !isIdentByte(hay[idx-1])
					after := idx+len(needle) >= len(hay) || !isIdentByte(hay[idx+len(needle)])
					if before && after {
						return tsLocation{rel: src.rel, line: i + 1, col: idx + 1, text: line[idx : idx+len(needle)]}, true
					}
					from = idx + 1
				}
			}
		}
	}
	return tsLocation{}, false
}

func displayPath(displayDir, rel string) string {
	path := filepath.Join(displayDir, rel)
	if wd, err := os.Getwd(); err == nil {
		if short, err := filepath.Rel(wd, path); err == nil && !strings.HasPrefix(short, "..") {
			return short
		}
	}
	return path
}

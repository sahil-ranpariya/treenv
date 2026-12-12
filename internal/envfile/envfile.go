// Package envfile edits dotenv files without disturbing bytes it does not need to change.
package envfile

import (
	"regexp"
	"strings"
)

const (
	blockBegin = "# >>> treenv"
	blockEnd   = "# <<< treenv"
)

var assignRe = regexp.MustCompile(`^(\s*(?:export\s+)?)([A-Za-z_][A-Za-z0-9_.]*)([ \t]*=)(.*)$`)

// line is one physical line. raw includes its terminator. For assignments,
// pre+quote+val+quote+post+eol is raw; Set only rebuilds raw from these parts.
type line struct {
	raw      string
	isAssign bool
	key      string
	pre      string // up to the value, without the opening quote
	quote    string // "", `"` or `'`
	val      string
	post     string // after the value (and closing quote): whitespace and comment
	eol      string
}

// File is a parsed dotenv file.
type File struct {
	lines []*line
	eol   string
}

const bom = "\xef\xbb\xbf"

// Parse never fails; unrecognised lines are kept verbatim.
func Parse(data []byte) *File {
	f := &File{eol: "\n"}
	s := string(data)
	seenEOL := false
	for len(s) > 0 {
		raw := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			raw, s = s[:i+1], s[i+1:]
		} else {
			s = ""
		}
		var l *line
		if len(f.lines) == 0 && strings.HasPrefix(raw, bom) {
			// A UTF-8 BOM would hide the first key; match without it but keep it in the bytes.
			l = parseLine(raw[len(bom):])
			l.raw, l.pre = bom+l.raw, bom+l.pre
		} else {
			l = parseLine(raw)
		}
		if !seenEOL && l.eol != "" {
			f.eol, seenEOL = l.eol, true
		}
		f.lines = append(f.lines, l)
	}
	return f
}

func parseLine(raw string) *line {
	body, eol := raw, ""
	if strings.HasSuffix(body, "\r\n") {
		body, eol = body[:len(body)-2], "\r\n"
	} else if strings.HasSuffix(body, "\n") {
		body, eol = body[:len(body)-1], "\n"
	}
	l := &line{raw: raw, eol: eol}
	m := assignRe.FindStringSubmatch(body)
	if m == nil {
		return l
	}
	l.isAssign, l.key = true, m[2]
	rest := strings.TrimLeft(m[4], " \t")
	ws := m[4][:len(m[4])-len(rest)]
	l.pre = m[1] + m[2] + m[3] + ws
	if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
		if end := closingQuote(rest); end > 0 {
			l.quote, l.val, l.post = rest[:1], rest[1:end], rest[end+1:]
			return l
		}
	}
	if ws != "" && strings.HasPrefix(rest, "#") { // empty value, comment only
		l.pre, l.post = m[1]+m[2]+m[3], ws+rest
		return l
	}
	// Unquoted: the value runs up to the first blank followed by "#", minus trailing blanks.
	cut := len(rest)
	for i := 0; i+1 < len(rest); i++ {
		if (rest[i] == ' ' || rest[i] == '\t') && rest[i+1] == '#' {
			cut = i
			break
		}
	}
	val := strings.TrimRight(rest[:cut], " \t")
	l.val, l.post = val, rest[len(val):]
	return l
}

// closingQuote returns the index of the quote matching rest[0], or -1.
// Double quotes honour backslash escapes (the value is not unescaped).
func closingQuote(rest string) int {
	q := rest[0]
	for i := 1; i < len(rest); i++ {
		switch {
		case rest[i] == '\\' && q == '"':
			i++
		case rest[i] == q:
			return i
		}
	}
	return -1
}

// Get returns the unquoted value of the last occurrence of key.
func (f *File) Get(key string) (string, bool) {
	for i := len(f.lines) - 1; i >= 0; i-- {
		if l := f.lines[i]; l.isAssign && l.key == key {
			return l.val, true
		}
	}
	return "", false
}

// Map returns every key with its value; the last occurrence wins.
func (f *File) Map() map[string]string {
	m := map[string]string{}
	for _, l := range f.lines {
		if l.isAssign {
			m[l.key] = l.val
		}
	}
	return m
}

// Quote returns the quote ("", `"` or `'`) around the value of the last occurrence of key.
func (f *File) Quote(key string) string {
	for i := len(f.lines) - 1; i >= 0; i-- {
		if l := f.lines[i]; l.isAssign && l.key == key {
			return l.quote
		}
	}
	return ""
}

// Set rewrites every occurrence of key in place, or appends it unquoted to the managed block.
func (f *File) Set(key, value string) { f.SetQuoted(key, value, "") }

// SetQuoted is Set, but an appended line wraps value in quote ("", `"` or `'`), so a value copied from a
// quoted line keeps its meaning ("#" or "$(...)" inside it). Existing lines keep their own quote.
func (f *File) SetQuoted(key, value, quote string) {
	found := false
	for _, l := range f.lines {
		if l.isAssign && l.key == key {
			found = true
			l.val = value
			l.raw = l.pre + l.quote + l.val + l.quote + l.post + l.eol
		}
	}
	if found {
		return
	}
	nl := parseLine(key + "=" + quote + value + quote + f.eol)
	begin, end := f.block()
	if begin < 0 {
		f.appendBlockStart()
		f.lines = append(f.lines, parseLine(blockBegin+f.eol), parseLine(blockEnd+f.eol))
		end = len(f.lines) - 1
	}
	f.lines = append(f.lines[:end], append([]*line{nl}, f.lines[end:]...)...)
}

// block returns the indexes of the managed block markers, or -1, -1.
func (f *File) block() (int, int) {
	begin := -1
	for i, l := range f.lines {
		switch strings.TrimSpace(l.raw) {
		case blockBegin:
			begin = i
		case blockEnd:
			if begin >= 0 {
				return begin, i
			}
		}
	}
	return -1, -1
}

// appendBlockStart makes the file end in a newline followed by one blank line (if it has content).
func (f *File) appendBlockStart() {
	n := len(f.lines)
	if n == 0 {
		return
	}
	if last := f.lines[n-1]; last.eol == "" {
		last.eol = f.eol
		last.raw += f.eol
	}
	if strings.TrimSpace(f.lines[n-1].raw) != "" {
		f.lines = append(f.lines, parseLine(f.eol))
	}
}

// Bytes serialises the file.
func (f *File) Bytes() []byte {
	var b strings.Builder
	for _, l := range f.lines {
		b.WriteString(l.raw)
	}
	return []byte(b.String())
}

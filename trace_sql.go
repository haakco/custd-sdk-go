package custd

import (
	"regexp"
	"strings"
)

const (
	// maxSQLInputBytes is how much of a query is kept and read, so a large insert costs no memory or time.
	maxSQLInputBytes = 8192
	maxSQLCharacters = 300
	sqlCutMark       = "..."
)

// sqlQuotesAsMySQL says for each SQL system whether \ escapes, " starts a string and # starts a comment.
var sqlQuotesAsMySQL = map[string]bool{"postgresql": false, "sqlite": false, "microsoft.sql_server": false, "mysql": true, "mariadb": true}

var (
	sqlListPattern = regexp.MustCompile(`(?i)\bin\s*\(\s*\?(?:\s*,\s*\?)*\s*\)`)
	sqlUUIDPattern = regexp.MustCompile(`^(?i:[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})`)
)

// sqlWithoutValues turns a query into text without its values. It is empty for a system whose quoting is not known,
// because a guess could leave a value in the text.
func sqlWithoutValues(system, sql string) string {
	isMySQL, isKnown := sqlQuotesAsMySQL[system]
	if !isKnown {
		return ""
	}
	scanner := sqlScanner{text: sql[:min(len(sql), maxSQLInputBytes)], isMySQL: isMySQL}
	text := sqlListPattern.ReplaceAllLiteralString(scanner.withoutValues(), "IN (?)")
	text = strings.Trim(text, " \t\n\r\v\x00")
	if truncateRunes(text, maxSQLCharacters) == text {
		return text
	}
	return truncateRunes(text, maxSQLCharacters-len(sqlCutMark)) + sqlCutMark
}

// sqlScanner reads SQL from left to right. Its methods return where the part that starts at i ends, or i when there is no
// such part. A part that never ends goes on to the end of the text, because a value must not stay when the text was cut
// in it.
type sqlScanner struct {
	text    string
	isMySQL bool
}

func (s sqlScanner) withoutValues() string {
	var out strings.Builder
	for i := 0; i < len(s.text); {
		if end := s.space(i); end > i {
			out.WriteByte(' ')
			i = end
		} else if end := s.name(i); end > i {
			out.WriteString(s.text[i:end])
			i = end
		} else if end := s.value(i); end > i {
			out.WriteByte('?')
			i = end
		} else {
			out.WriteByte(s.text[i])
			i++
		}
	}
	return out.String()
}

// at is 0 outside the text.
func (s sqlScanner) at(i int) byte {
	if i < 0 || i >= len(s.text) {
		return 0
	}
	return s.text[i]
}

// until is where the first mark at or after i starts, or the end of the text.
func (s sqlScanner) until(i int, mark string) int {
	if found := strings.Index(s.text[i:], mark); found >= 0 {
		return i + found
	}
	return len(s.text)
}

// space takes white space and comments together.
func (s sqlScanner) space(i int) int {
	for i < len(s.text) {
		switch rest := s.text[i:]; {
		case strings.IndexByte(" \t\n\v\f\r", rest[0]) >= 0:
			i++
		case strings.HasPrefix(rest, "--") || (s.isMySQL && rest[0] == '#'):
			i = s.until(i, "\n")
		case strings.HasPrefix(rest, "/*"):
			i = s.comment(i)
		default:
			return i
		}
	}
	return i
}

// comment takes a block comment with the ones inside it.
func (s sqlScanner) comment(i int) int {
	depth := 0
	for i < len(s.text) {
		switch rest := s.text[i:]; {
		case strings.HasPrefix(rest, "/*"):
			depth++
			i += 2
		case strings.HasPrefix(rest, "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return i
}

// name takes a quoted name, which stays. One that never ends is a value.
func (s sqlScanner) name(i int) int {
	if s.isMySQL {
		if s.text[i] != '`' {
			return i
		}
		if end := s.until(i+1, "`"); end < len(s.text) {
			return end + 1
		}
		return i
	}
	if s.text[i] != '"' {
		return i
	}
	if end, isClosed := s.quoted(i, false); isClosed {
		return end
	}
	return i
}

// quoted takes what is between the quote at i and the next one that is not doubled or escaped.
func (s sqlScanner) quoted(i int, hasEscapes bool) (end int, isClosed bool) {
	quote := s.text[i]
	for i++; i < len(s.text); i++ {
		switch {
		case hasEscapes && s.text[i] == '\\':
			i++
		case s.text[i] != quote:
		case s.at(i+1) == quote:
			i++
		default:
			return i + 1, true
		}
	}
	return len(s.text), false
}

func (s sqlScanner) value(i int) int {
	isAfterWord := isSQLWord(s.at(i - 1))
	if end := s.stringValue(i, isAfterWord); end > i {
		return end
	}
	if !isAfterWord && sqlUUIDPattern.MatchString(s.text[i:]) && !isSQLWord(s.at(i+36)) {
		return i + 36
	}
	if isAfterWord || s.at(i-1) == '$' {
		return i
	}
	if end := s.dollarQuoted(i); end > i {
		return end
	}
	if end := s.placeholder(i); end > i {
		return end
	}
	return s.number(i)
}

// stringValue takes a string with its prefix, such as N'...'.
func (s sqlScanner) stringValue(i int, isAfterWord bool) int {
	quoteAt, hasEscapes := i, s.isMySQL
	if !isAfterWord {
		switch lower(s.text[i]) {
		case 'e':
			if s.at(i+1) == '\'' {
				quoteAt, hasEscapes = i+1, true
			}
		case 'n', 'b', 'x':
			quoteAt = i + 1
		case 'u':
			if s.at(i+1) == '&' {
				quoteAt = i + 2
			}
		}
	}
	switch quote := s.at(quoteAt); {
	case quote == '\'' || (quote == '"' && s.isMySQL):
		end, _ := s.quoted(quoteAt, hasEscapes)
		return end
	case quote == '"' || (quote == '`' && s.isMySQL):
		// A name that never ends, or that has the prefix of a string.
		return len(s.text)
	default:
		return i
	}
}

// dollarQuoted takes $$...$$ and $tag$...$tag$.
func (s sqlScanner) dollarQuoted(i int) int {
	if s.text[i] != '$' {
		return i
	}
	tagEnd := i + 1
	if !isDigit(s.at(tagEnd)) {
		tagEnd = s.word(tagEnd)
	}
	if s.at(tagEnd) != '$' {
		return i
	}
	mark := s.text[i : tagEnd+1]
	return min(s.until(tagEnd+1, mark)+len(mark), len(s.text))
}

// placeholder takes $1, :name, %s and %(name)s, so that every driver gives the same text.
func (s sqlScanner) placeholder(i int) int {
	next := s.at(i + 1)
	switch s.text[i] {
	case '$':
		end := i + 1
		for isDigit(s.at(end)) {
			end++
		}
		if end > i+1 {
			return end
		}
	case ':':
		if s.at(i-1) != ':' && isSQLWord(next) && !isDigit(next) {
			return s.word(i + 1)
		}
	case '%':
		end := i + 1
		if next == '(' {
			end = s.word(i + 2)
			if end == i+2 || s.at(end) != ')' {
				return i
			}
			end++
		}
		if lower(s.at(end)) == 's' && !isSQLWord(s.at(end+1)) {
			return end + 1
		}
	}
	return i
}

func (s sqlScanner) number(i int) int {
	end := i
	if s.text[end] == '.' {
		end++
	}
	if !isDigit(s.at(end)) {
		return i
	}
	for end++; end < len(s.text); end++ {
		c := s.text[end]
		isExponentSign := (c == '+' || c == '-') && lower(s.text[end-1]) == 'e'
		if !isSQLWord(c) && c != '.' && !isExponentSign {
			break
		}
	}
	return end
}

func (s sqlScanner) word(i int) int {
	for isSQLWord(s.at(i)) {
		i++
	}
	return i
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func isSQLWord(c byte) bool {
	return c == '_' || isDigit(c) || (lower(c) >= 'a' && lower(c) <= 'z')
}

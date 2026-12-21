package inspector

import (
	"regexp"
	"strings"
)

const (
	selectKeyword = "SELECT"
	countKeyword  = "COUNT"
	maxShapeBytes = 8192
)

type countState uint8

const (
	countAbsent countState = iota
	countUnknown
	countFound
)

// A partial scan can establish the presence of COUNT, never its absence.
func (c countState) incomplete() countState {
	return max(c, countUnknown)
}

var columnList = regexp.MustCompile(`(?:_\.)?_(?:, (?:_\.)?_)+`)

// Only fixed tokens can reach the client. Never splice parts of the SQL
// into the output, including names, comments or the contents of quoted text.
// For unrecognized syntax, keep only the aggregate measurements.
func shape(sql string, debug bool) (string, countState) {
	if len(sql) > maxShapeBytes {
		_, status := scanSelect(sql[:maxShapeBytes], false)
		return "", status.incomplete()
	}
	return scanSelect(sql, debug)
}

func scanSelect(sql string, debug bool) (string, countState) {
	var out template
	sawSelect, afterCount := false, false
	status := countAbsent
	for len(sql) > 0 {
		sql = strings.TrimLeft(sql, " \n\r\t")
		if sql == "" {
			break
		}
		if !sawSelect {
			if rest, ok := afterComment(sql); ok {
				sql, debug = rest, false
				continue
			}
		}
		token, n := nextToken(sql)
		if n == 0 || (!sawSelect && token != selectKeyword) {
			return "", status.incomplete()
		}
		sawSelect = true
		if afterCount && token == "(" {
			status = countFound
			if !debug {
				return "", status
			}
		}
		afterCount = token == countKeyword
		if debug {
			out.add(token)
			if out.Len() > 512 {
				debug = false
			}
		}
		sql = sql[n:]
	}
	if !sawSelect {
		return "", countUnknown
	}
	if !debug {
		return "", status
	}
	return columnList.ReplaceAllString(out.String(), "…"), status
}

// Look past plain leading comments for metrics only. Nested and executable
// comments depend on the dialect, so leave the result unknown.
func afterComment(sql string) (string, bool) {
	if strings.HasPrefix(sql, "-- ") {
		_, rest, ok := strings.Cut(sql, "\n")
		return rest, ok
	}
	if !strings.HasPrefix(sql, "/*") || strings.HasPrefix(sql, "/*!") || strings.HasPrefix(sql, "/*M!") {
		return "", false
	}
	body, rest, ok := strings.Cut(sql[2:], "*/")
	return rest, ok && !strings.Contains(body, "/*")
}

func nextToken(sql string) (string, int) {
	c := sql[0]
	switch c {
	case '\'', '"', 0x60:
		return quoted(sql, c)
	case '?':
		return "?", 1
	case '(':
		return "(", 1
	case ')':
		return ")", 1
	case ',':
		return ",", 1
	case '.':
		return ".", 1
	case '*':
		return "*", 1
	case '=', '<', '>', '!':
		if len(sql) > 1 && (sql[1] == '=' || sql[1] == '>') {
			return "op", 2
		}
		if c == '=' {
			return "=", 1
		}
		return "op", 1
	case '$':
		n := digits(sql[1:])
		if n == 0 {
			return "", 0
		}
		return "?", n + 1
	}
	if n := digits(sql); n > 0 {
		return "?", n
	}
	n := 0
	for n < len(sql) && (letter(sql[n]) || sql[n] == '_' || sql[n] >= '0' && sql[n] <= '9') {
		n++
	}
	if n == 0 {
		return "", 0
	}
	return keyword(sql[:n]), n
}

func letter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func digits(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

func quoted(sql string, quote byte) (string, int) {
	for j := 1; j < len(sql); j++ {
		if sql[j] == '\\' || sql[j] == 0 {
			return "", 0
		}
		if sql[j] != quote {
			continue
		}
		if j+1 < len(sql) && sql[j+1] == quote {
			j++
			continue
		}
		if quote == '\'' {
			return "?", j + 1
		}
		return "_", j + 1
	}
	return "", 0
}

type template struct {
	strings.Builder
	previous string
}

func (p *template) add(token string) {
	if p.previous != "" && p.previous != "." && p.previous != "(" && token != "." && token != "," && token != ")" &&
		(p.previous != countKeyword || token != "(") {
		_ = p.WriteByte(' ')
	}
	_, _ = p.WriteString(token)
	p.previous = token
}

func keyword(word string) string {
	key := strings.ToUpper(word)
	switch key {
	case selectKeyword, countKeyword, "FROM", "WHERE", "DISTINCT", "INNER", "JOIN", "LEFT", "ON", "AND", "OR", "AS", "IS",
		"NOT", "NULL", "IN", "EXISTS", "LIKE", "ORDER", "GROUP", "BY", "ASC", "DESC", "LIMIT", "OFFSET":
		return key
	}
	return "_"
}

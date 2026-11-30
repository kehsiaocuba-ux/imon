package monitor

import (
	"encoding/json"
	"errors"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// parsedItem / parsedLine are a history line as loaded into memory.
type parsedItem struct {
	url    string
	at     int64 // unix seconds
	status int
	ms     float64
	ok     bool
	err    string
	ref    bool
	cycle  string
}

type parsedLine struct {
	cycle string
	items []parsedItem
	gap   *Gap       // audit lines
	event *lineEvent //
}

// interner shares the backing memory of strings that repeat on every line
// (URLs, error names), so loading a long history allocates very little.
type interner map[string]string

func (in interner) bytes(b []byte) string {
	if s, ok := in[string(b)]; ok { // no allocation for the lookup
		return s
	}
	s := string(b)
	in[s] = s
	return s
}

func (in interner) str(s string) string {
	if v, ok := in[s]; ok {
		return v
	}
	in[s] = s
	return s
}

var errSyntax = errors.New("unexpected history line format")

// parseLine reads one history line. A fast hand-written reader handles the
// format imon writes (any key order, any spacing); anything else valid JSON
// (e.g. a file edited by hand) goes through encoding/json.
func parseLine(data []byte, in interner) (parsedLine, error) {
	p := lineReader{b: data, in: in}
	if l, ok := p.line(); ok {
		return l, nil
	}
	var l line
	if err := json.Unmarshal(data, &l); err != nil {
		return parsedLine{}, err
	}
	out := parsedLine{cycle: l.Cycle, items: make([]parsedItem, 0, len(l.Results)), gap: l.Gap, event: l.Event}
	if l.Gap == nil && l.Event == nil && l.Results == nil && l.Cycle == "" {
		return parsedLine{}, errSyntax
	}
	for _, it := range l.Results {
		t, ok, err := ParseTimestamp(it.At)
		if err != nil || !ok {
			return parsedLine{}, errSyntax
		}
		out.items = append(out.items, parsedItem{url: in.str(it.URL), at: t.Unix(), status: it.Status, ms: it.MS, ok: it.OK,
			err: in.str(it.Error), ref: it.Ref, cycle: it.Cycle})
	}
	return out, nil
}

// lineReader is a minimal JSON reader for history lines.
type lineReader struct {
	b  []byte
	i  int
	in interner
}

func (p *lineReader) ws() {
	for p.i < len(p.b) {
		switch p.b[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *lineReader) eat(c byte) bool {
	p.ws()
	if p.i < len(p.b) && p.b[p.i] == c {
		p.i++
		return true
	}
	return false
}

// rawString returns the bytes of a string without escapes (ok=false if it has any).
func (p *lineReader) rawString() ([]byte, bool, bool) {
	p.ws()
	if p.i >= len(p.b) || p.b[p.i] != '"' {
		return nil, false, false
	}
	start := p.i + 1
	for j := start; j < len(p.b); j++ {
		switch c := p.b[j]; {
		case c == '"':
			p.i = j + 1
			return p.b[start:j], true, true
		case c == '\\':
			return nil, false, true
		case c < 0x20:
			return nil, false, false
		}
	}
	return nil, false, false
}

// str reads a string value (with escapes when needed).
func (p *lineReader) str() (string, bool) {
	save := p.i
	raw, plain, ok := p.rawString()
	if !ok {
		return "", false
	}
	if plain {
		return p.in.bytes(raw), true
	}
	p.i = save
	p.ws()
	// slow path: decode escapes
	var out []byte
	j := p.i + 1
	for j < len(p.b) {
		c := p.b[j]
		switch {
		case c == '"':
			p.i = j + 1
			return p.in.bytes(out), true
		case c == '\\':
			if j+1 >= len(p.b) {
				return "", false
			}
			e := p.b[j+1]
			j += 2
			switch e {
			case '"', '\\', '/':
				out = append(out, e)
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'u':
				r, n := p.hex4(j)
				if n == 0 {
					return "", false
				}
				j += n
				if utf16.IsSurrogate(r) {
					if j+6 <= len(p.b) && p.b[j] == '\\' && p.b[j+1] == 'u' {
						if r2, n2 := p.hex4(j + 2); n2 > 0 {
							r = utf16.DecodeRune(r, r2)
							j += 2 + n2
						}
					}
				}
				out = utf8.AppendRune(out, r)
			default:
				return "", false
			}
		case c < 0x20:
			return "", false
		default:
			out = append(out, c)
			j++
		}
	}
	return "", false
}

func (p *lineReader) hex4(j int) (rune, int) {
	if j+4 > len(p.b) {
		return 0, 0
	}
	v, err := strconv.ParseUint(string(p.b[j:j+4]), 16, 32)
	if err != nil {
		return 0, 0
	}
	return rune(v), 4
}

func (p *lineReader) number() (float64, bool) {
	p.ws()
	start := p.i
	for p.i < len(p.b) {
		c := p.b[p.i]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
			p.i++
			continue
		}
		break
	}
	if start == p.i {
		return 0, false
	}
	v, err := strconv.ParseFloat(string(p.b[start:p.i]), 64)
	return v, err == nil
}

func (p *lineReader) boolean() (bool, bool) {
	p.ws()
	switch {
	case len(p.b)-p.i >= 4 && string(p.b[p.i:p.i+4]) == "true":
		p.i += 4
		return true, true
	case len(p.b)-p.i >= 5 && string(p.b[p.i:p.i+5]) == "false":
		p.i += 5
		return false, true
	}
	return false, false
}

// line reads {"cycle": "...", "results": [ {...}, ... ]}.
func (p *lineReader) line() (parsedLine, bool) {
	var l parsedLine
	if !p.eat('{') {
		return l, false
	}
	if p.eat('}') {
		return l, false
	}
	for {
		key, plain, ok := p.rawString()
		if !ok || !plain || !p.eat(':') {
			return l, false
		}
		switch string(key) {
		case "cycle":
			s, ok := p.str()
			if !ok {
				return l, false
			}
			l.cycle = s
		case "results":
			if !p.eat('[') {
				return l, false
			}
			if !p.eat(']') {
				for {
					it, ok := p.item()
					if !ok {
						return l, false
					}
					l.items = append(l.items, it)
					if p.eat(']') {
						break
					}
					if !p.eat(',') {
						return l, false
					}
				}
			}
		default:
			return l, false // unknown key: let encoding/json decide
		}
		if p.eat('}') {
			p.ws()
			return l, p.i == len(p.b)
		}
		if !p.eat(',') {
			return l, false
		}
	}
}

func (p *lineReader) item() (parsedItem, bool) {
	var it parsedItem
	if !p.eat('{') {
		return it, false
	}
	haveAt := false
	for {
		key, plain, ok := p.rawString()
		if !ok || !plain || !p.eat(':') {
			return it, false
		}
		switch string(key) {
		case "url":
			if it.url, ok = p.str(); !ok {
				return it, false
			}
		case "at":
			raw, plain, ok := p.rawString()
			if !ok {
				return it, false
			}
			if plain {
				it.at, ok = fastISO(raw)
			}
			if !plain || !ok {
				return it, false
			}
			haveAt = true
		case "status":
			v, ok := p.number()
			if !ok {
				return it, false
			}
			it.status = int(v)
		case "ms":
			if it.ms, ok = p.number(); !ok {
				return it, false
			}
		case "ok":
			if it.ok, ok = p.boolean(); !ok {
				return it, false
			}
		case "error":
			if it.err, ok = p.str(); !ok {
				return it, false
			}
		case "ref":
			if it.ref, ok = p.boolean(); !ok {
				return it, false
			}
		case "cycle":
			if it.cycle, ok = p.str(); !ok {
				return it, false
			}
		default:
			return it, false
		}
		if p.eat('}') {
			return it, haveAt
		}
		if !p.eat(',') {
			return it, false
		}
	}
}

// fastISO parses the canonical "2006-01-02T15:04:05+00:00" into unix seconds.
func fastISO(b []byte) (int64, bool) {
	if len(b) != 25 || b[4] != '-' || b[7] != '-' || b[10] != 'T' || b[13] != ':' || b[16] != ':' || string(b[19:]) != "+00:00" {
		return 0, false
	}
	num := func(s []byte) (int64, bool) {
		var v int64
		for _, c := range s {
			if c < '0' || c > '9' {
				return 0, false
			}
			v = v*10 + int64(c-'0')
		}
		return v, true
	}
	y, ok1 := num(b[0:4])
	mo, ok2 := num(b[5:7])
	d, ok3 := num(b[8:10])
	h, ok4 := num(b[11:13])
	mi, ok5 := num(b[14:16])
	s, ok6 := num(b[17:19])
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) || mo < 1 || mo > 12 || d < 1 || d > 31 || h > 23 || mi > 59 || s > 59 {
		return 0, false
	}
	return daysFromCivil(y, mo, d)*86400 + h*3600 + mi*60 + s, true
}

// daysFromCivil returns the days since 1970-01-01 (proleptic Gregorian calendar).
func daysFromCivil(y, m, d int64) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

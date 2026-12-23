package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// node is a JSON value that keeps object keys in document order and numbers as written.
type node struct {
	kind  byte // '{', '[', '"', or 'l' for a literal (number, true, false, null)
	keys  []string
	vals  []*node
	str   string
	token string
}

func parseNode(dec *json.Decoder) (*node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("parsing JSON: %w", err)
	}
	switch t := tok.(type) {
	case json.Delim:
		n := &node{kind: '{'}
		if t == '[' {
			n.kind = '['
		}
		for dec.More() {
			if n.kind == '{' {
				k, err := dec.Token()
				if err != nil {
					return nil, fmt.Errorf("parsing JSON: %w", err)
				}
				ks, ok := k.(string)
				if !ok {
					return nil, errors.New("parsing JSON: object key is not a string")
				}
				n.keys = append(n.keys, ks)
			}
			v, err := parseNode(dec)
			if err != nil {
				return nil, err
			}
			n.vals = append(n.vals, v)
		}
		if _, err := dec.Token(); err != nil { // the closing delimiter
			return nil, fmt.Errorf("parsing JSON: %w", err)
		}
		return n, nil
	case string:
		return &node{kind: '"', str: t}, nil
	case json.Number:
		return &node{kind: 'l', token: t.String()}, nil
	case bool:
		return &node{kind: 'l', token: fmt.Sprint(t)}, nil
	case nil:
		return &node{kind: 'l', token: "null"}, nil
	}
	return nil, fmt.Errorf("parsing JSON: unexpected token %v", tok)
}

// jqString quotes a string the way jq prints it: ", \ and control characters escaped (\b \f \n \r \t,
// others as \u00XX, DEL as \u007f), everything else, non-ASCII included, as UTF-8.
func jqString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(b, `\u%04x`, r)
		case r == utf8.RuneError:
			b.WriteString("�")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

func (n *node) write(b *bytes.Buffer, depth int) {
	indent := strings.Repeat("  ", depth+1)
	switch n.kind {
	case '{', '[':
		closing := byte('}')
		if n.kind == '[' {
			closing = ']'
		}
		b.WriteByte(n.kind)
		if len(n.vals) == 0 {
			b.WriteByte(closing)
			return
		}
		b.WriteByte('\n')
		for i, v := range n.vals {
			b.WriteString(indent)
			if n.kind == '{' {
				jqString(b, n.keys[i])
				b.WriteString(": ")
			}
			v.write(b, depth+1)
			if i < len(n.vals)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteByte(closing)
	case '"':
		jqString(b, n.str)
	default:
		b.WriteString(n.token)
	}
}

// JQDelete removes the key at path from a JSON document and prints the result as `jq 'del(.a.b)'`
// does: two-space indentation, keys in their original order, a trailing newline. A missing key leaves
// the document as it was (re-printed).
func JQDelete(src []byte, path []string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	root, err := parseNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("parsing JSON: more than one value")
	}
	n := root
	for i, key := range path {
		if n.kind != '{' {
			break
		}
		idx := -1
		for j, k := range n.keys {
			if k == key {
				idx = j // jq uses the last of duplicate keys
			}
		}
		if idx < 0 {
			break
		}
		if i == len(path)-1 {
			n.keys = append(n.keys[:idx], n.keys[idx+1:]...)
			n.vals = append(n.vals[:idx], n.vals[idx+1:]...)
			break
		}
		n = n.vals[idx]
	}
	var b bytes.Buffer
	root.write(&b, 0)
	b.WriteByte('\n')
	return b.Bytes(), nil
}

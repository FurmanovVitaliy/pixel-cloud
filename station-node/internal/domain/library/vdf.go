package library

import (
	"errors"
	"fmt"
	"strings"
)

// vdf is a node of Valve's text KeyValues format, which Steam writes libraryfolders.vdf and
// the app manifests in: a string value or a block of keys.
type vdf struct {
	value string
	keys  []string
	block map[string]*vdf
}

// child returns the block's key, matched without case as Steam does; nil when absent.
func (v *vdf) child(key string) *vdf {
	if v == nil || v.block == nil {
		return nil
	}

	return v.block[strings.ToLower(key)]
}

// str returns the key's string value; "" when absent or a block.
func (v *vdf) str(key string) string {
	if c := v.child(key); c != nil {
		return c.value
	}

	return ""
}

// maxVDFDepth bounds the nesting a file may have; Steam's files have a handful of levels.
const maxVDFDepth = 32

// parseVDF reads a KeyValues text: quoted keys and values, blocks in braces, // comments.
// The returned node is the block of the file's top-level keys.
func parseVDF(text string) (*vdf, error) {
	p := &vdfParser{text: text}

	root, err := p.block(0, false)
	if err != nil {
		return nil, err
	}

	return root, nil
}

type vdfParser struct {
	text string
	pos  int
}

func (p *vdfParser) block(depth int, closed bool) (*vdf, error) {
	if depth > maxVDFDepth {
		return nil, errors.New("vdf: nested too deep")
	}

	node := &vdf{block: map[string]*vdf{}}

	for {
		tok, quoted, err := p.token()
		if err != nil {
			return nil, err
		}

		if end, endErr := p.blockEnd(tok, quoted, closed); end || endErr != nil {
			if endErr != nil {
				return nil, endErr
			}

			return node, nil
		}

		key := tok

		child, err := p.value(depth, key)
		if err != nil {
			return nil, err
		}

		lower := strings.ToLower(key)
		if _, seen := node.block[lower]; !seen {
			node.keys = append(node.keys, key)
		}

		node.block[lower] = child
	}
}

// blockEnd tells whether the token ends the block: the end of the text for the top level, a
// "}" for a nested block. A misplaced end or "{" is an error.
func (p *vdfParser) blockEnd(tok string, quoted, closed bool) (bool, error) {
	if quoted {
		return false, nil
	}

	switch tok {
	case "":
		if closed {
			return false, errors.New("vdf: block not closed")
		}

		return true, nil
	case "}":
		if !closed {
			return false, errors.New("vdf: unexpected }")
		}

		return true, nil
	default: // the only other token gives unquoted
		return false, fmt.Errorf("vdf: unexpected { at %d", p.pos)
	}
}

// value reads the value of key: a string or a nested block.
func (p *vdfParser) value(depth int, key string) (*vdf, error) {
	val, valQuoted, err := p.token()
	if err != nil {
		return nil, err
	}

	switch {
	case val == "{" && !valQuoted:
		return p.block(depth+1, true)
	case (val == "" || val == "}") && !valQuoted:
		return nil, fmt.Errorf("vdf: key %q has no value", key)
	default:
		return &vdf{value: val}, nil
	}
}

// token returns the next token: a string, "{" or "}"; "" and not quoted at the end.
func (p *vdfParser) token() (string, bool, error) {
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case strings.HasPrefix(p.text[p.pos:], "//"):
			if nl := strings.IndexByte(p.text[p.pos:], '\n'); nl >= 0 {
				p.pos += nl + 1
			} else {
				p.pos = len(p.text)
			}
		case c == '{' || c == '}':
			p.pos++
			return string(c), false, nil
		case c == '"':
			return p.quoted()
		default:
			start := p.pos
			for p.pos < len(p.text) && !strings.ContainsRune(" \t\r\n{}\"", rune(p.text[p.pos])) {
				p.pos++
			}

			return p.text[start:p.pos], true, nil
		}
	}

	return "", false, nil
}

func (p *vdfParser) quoted() (string, bool, error) {
	p.pos++ // the opening quote

	var b strings.Builder

	for p.pos < len(p.text) {
		c := p.text[p.pos]
		switch c {
		case '"':
			p.pos++
			return b.String(), true, nil
		case '\\':
			if p.pos+1 < len(p.text) {
				switch next := p.text[p.pos+1]; next {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(next)
				}

				p.pos += 2

				continue
			}
		}

		b.WriteByte(c)

		p.pos++
	}

	return "", false, errors.New("vdf: string not closed")
}

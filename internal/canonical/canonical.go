// Package canonical provides canonicalization and hashing for JSON, XML, and opaque bodies.
package canonical

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ContentTypeClass classifies a Content-Type into JSON, XML, or Opaque.
type ContentTypeClass int

const (
	Opaque ContentTypeClass = iota
	JSON
	XML
)

// ClassifyContentType determines the body class from a Content-Type header value.
func ClassifyContentType(ct string) ContentTypeClass {
	ct = strings.TrimSpace(strings.ToLower(ct))
	// Strip parameters (e.g., charset)
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	switch {
	case ct == "application/json" || strings.HasSuffix(ct, "+json"):
		return JSON
	case ct == "application/xml" || ct == "text/xml" || strings.HasSuffix(ct, "+xml"):
		return XML
	default:
		return Opaque
	}
}

// Canonicalize parses and canonicalizes the body according to the content type class.
// Returns the canonical form as bytes and any parse error.
func Canonicalize(body []byte, class ContentTypeClass) ([]byte, error) {
	switch class {
	case JSON:
		return canonicalizeJSON(body)
	case XML:
		return canonicalizeXML(body)
	default:
		return body, nil
	}
}

// Hash computes SHA-256 of the given bytes.
func Hash(data []byte) []byte {
	h := sha256.Sum256(data)
	return h[:]
}

// CanonicalizeAndHash parses, canonicalizes, and hashes the body.
func CanonicalizeAndHash(body []byte, contentType string) ([]byte, error) {
	class := ClassifyContentType(contentType)
	canonical, err := Canonicalize(body, class)
	if err != nil {
		return nil, err
	}
	return Hash(canonical), nil
}

// --- JSON Canonicalization ---

func canonicalizeJSON(data []byte) ([]byte, error) {
	var raw interface{}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := d.Decode(&raw); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	// Check for trailing content
	var extra json.RawMessage
	if d.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid JSON: trailing content after value")
	}

	normalized, err := normalizeJSONValue(raw)
	if err != nil {
		return nil, err
	}
	return json.Marshal(normalized)
}

func normalizeJSONValue(v interface{}) (interface{}, error) {
	switch val := v.(type) {
	case map[string]interface{}:
		return normalizeJSONObject(val)
	case []interface{}:
		return normalizeJSONArray(val)
	case json.Number:
		return normalizeJSONNumber(val)
	default:
		return val, nil
	}
}

func normalizeJSONObject(m map[string]interface{}) (interface{}, error) {
	// Check for duplicate keys by re-parsing would be complex;
	// Go's json decoder merges duplicates, so we rely on the decoder behavior.
	// For strict duplicate rejection, we'd need a custom parser.
	// The standard library keeps the last value for duplicate keys.
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ordered := make([][2]interface{}, 0, len(m))
	for _, k := range keys {
		nv, err := normalizeJSONValue(m[k])
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, [2]interface{}{k, nv})
	}
	return orderedMap(ordered), nil
}

// orderedMap is a helper that marshals as a JSON object with sorted keys.
type orderedMap [][2]interface{}

func (om orderedMap) MarshalJSON() ([]byte, error) {
	var buf strings.Builder
	buf.WriteByte('{')
	for i, kv := range om {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := json.Marshal(kv[0])
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(kv[1])
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return []byte(buf.String()), nil
}

func normalizeJSONArray(arr []interface{}) (interface{}, error) {
	result := make([]interface{}, len(arr))
	for i, v := range arr {
		nv, err := normalizeJSONValue(v)
		if err != nil {
			return nil, err
		}
		result[i] = nv
	}
	return result, nil
}

func normalizeJSONNumber(n json.Number) (interface{}, error) {
	// Try integer first
	if i, err := n.Int64(); err == nil {
		// Check if it's representable as a float64 without precision loss
		f := float64(i)
		if int64(f) == i {
			return json.Number(formatCanonicalNumber(f)), nil
		}
		return n, nil
	}
	f, err := n.Float64()
	if err != nil {
		return nil, fmt.Errorf("invalid JSON number %q: %w", n.String(), err)
	}
	return json.Number(formatCanonicalNumber(f)), nil
}

// formatCanonicalNumber formats a float64 into a canonical string representation.
func formatCanonicalNumber(f float64) string {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	// If it's an integer value, format without decimal
	if f == math.Trunc(f) && !math.IsInf(f, 0) && math.Abs(f) < 1e18 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// --- XML Canonicalization ---

func canonicalizeXML(data []byte) ([]byte, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	var buf strings.Builder
	if err := canonicalizeXMLTokens(decoder, &buf); err != nil {
		return nil, fmt.Errorf("invalid XML: %w", err)
	}
	return []byte(buf.String()), nil
}

func canonicalizeXMLTokens(d *xml.Decoder, buf *strings.Builder) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			buf.WriteByte('<')
			if t.Name.Space != "" {
				buf.WriteString(t.Name.Space)
				buf.WriteByte(':')
			}
			buf.WriteString(t.Name.Local)

			// Sort attributes by qualified name
			attrs := make([]xml.Attr, len(t.Attr))
			copy(attrs, t.Attr)
			sort.Slice(attrs, func(i, j int) bool {
				ai := qualifiedName(attrs[i].Name)
				aj := qualifiedName(attrs[j].Name)
				return ai < aj
			})
			for _, a := range attrs {
				buf.WriteByte(' ')
				if a.Name.Space != "" {
					buf.WriteString(a.Name.Space)
					buf.WriteByte(':')
				}
				buf.WriteString(a.Name.Local)
				buf.WriteString("=\"")
				buf.WriteString(xmlEscape(a.Value))
				buf.WriteByte('"')
			}
			buf.WriteByte('>')
		case xml.EndElement:
			buf.WriteString("</")
			if t.Name.Space != "" {
				buf.WriteString(t.Name.Space)
				buf.WriteByte(':')
			}
			buf.WriteString(t.Name.Local)
			buf.WriteByte('>')
		case xml.CharData:
			// Preserve text content (including whitespace inside elements)
			buf.WriteString(xmlEscape(string(t)))
		case xml.Comment:
			// Strip comments
		case xml.ProcInst:
			// Keep processing instructions
			buf.WriteString("<?")
			buf.WriteString(t.Target)
			if len(t.Inst) > 0 {
				buf.WriteByte(' ')
				buf.Write(t.Inst)
			}
			buf.WriteString("?>")
		case xml.Directive:
			// Keep directives
			buf.WriteString("<!")
			buf.Write(t)
			buf.WriteByte('>')
		}
	}
}

func qualifiedName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

// Package export renders fetched 1Password items as backup.json and as a
// tab-separated backup.csv matching 1Password's native export columns.
package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/aerixity-labs/vaulby/internal/jscompat"
)

// Item is the part of `op item get` output the TSV needs; backup.json keeps the raw output.
// Fields are read with JavaScript semantics, so an unexpected JSON type never fails a backup.
type Item struct {
	Title    Text    `json:"title"`
	URLs     []URL   `json:"urls"`
	Tags     []Text  `json:"tags"`
	Favorite Truthy  `json:"favorite"`
	State    Exact   `json:"state"`
	Fields   []Field `json:"fields"`
}

// URL is one of an item's websites. A nil Href means the key is missing or
// null, which falls back to the first URL's href.
type URL struct {
	Primary Truthy `json:"primary"`
	Href    *Text  `json:"href"`
}

// Field is one field of an item.
type Field struct {
	Type    Exact `json:"type"`
	Purpose Exact `json:"purpose"`
	Value   Text  `json:"value"`
}

// Text is a JSON value read as JavaScript's String(value), as papaparse did for every cell:
// 1.50 → "1.5", 1e21 → "1e+21", null → "", arrays comma-joined, objects "[object Object]".
type Text string

// UnmarshalJSON implements json.Unmarshaler.
func (t *Text) UnmarshalJSON(data []byte) error {
	value, err := decodeAny(data)
	if err != nil {
		return err
	}

	*t = Text(jsString(value))

	return nil
}

// Truthy is a JSON value read as a JavaScript condition: false, null, 0 and
// "" are false; anything else, including empty arrays and objects, is true.
type Truthy bool

// UnmarshalJSON implements json.Unmarshaler.
func (b *Truthy) UnmarshalJSON(data []byte) error {
	value, err := decodeAny(data)
	if err != nil {
		return err
	}

	switch v := value.(type) {
	case nil:
		*b = false
	case bool:
		*b = Truthy(v)
	case string:
		*b = v != ""
	case json.Number:
		n, _ := strconv.ParseFloat(v.String(), 64)
		*b = n != 0
	default:
		*b = true
	}

	return nil
}

// Exact is a JSON value compared with === against a string: the string, or "" for any
// other JSON type, which never equals a non-empty constant.
type Exact string

// UnmarshalJSON implements json.Unmarshaler.
func (e *Exact) UnmarshalJSON(data []byte) error {
	value, err := decodeAny(data)
	if err != nil {
		return err
	}

	s, _ := value.(string)
	*e = Exact(s)

	return nil
}

func decodeAny(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode value: %w", err)
	}

	return value, nil
}

func jsString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case json.Number:
		// An out-of-range literal still parses to ±Inf, which JavaScript prints as Infinity.
		n, _ := strconv.ParseFloat(v.String(), 64)

		return jscompat.FormatNumber(n)
	case []any:
		parts := make([]string, len(v))
		for i, element := range v {
			parts[i] = jsString(element)
		}

		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// columns is the column order of 1Password's native CSV export.
var columns = [...]string{"Title", "Url", "Username", "Password", "OTPAuth", "Favorite", "Archived", "Tags", "Notes"}

// Row is one TSV row, in the column order of 1Password's native CSV export.
type Row [len(columns)]string

// Flatten maps an item to a TSV row.
func Flatten(item Item) Row {
	find := func(match func(Field) bool) string {
		for _, field := range item.Fields {
			if match(field) {
				return string(field.Value)
			}
		}

		return ""
	}

	tags := make([]string, len(item.Tags))
	for i, tag := range item.Tags {
		tags[i] = string(tag)
	}

	return Row{
		string(item.Title),
		primaryURL(item.URLs),
		find(func(f Field) bool { return f.Purpose == "USERNAME" }),
		find(func(f Field) bool { return f.Purpose == "PASSWORD" }),
		find(func(f Field) bool { return f.Type == "OTP" }),
		strconv.FormatBool(bool(item.Favorite)),
		strconv.FormatBool(item.State == "ARCHIVED"),
		strings.Join(tags, ";"),
		find(func(f Field) bool { return f.Purpose == "NOTES" }),
	}
}

// urls.find(u => u.primary)?.href ?? urls[0]?.href ?? "": a primary URL
// without an href falls back to the first URL's.
func primaryURL(urls []URL) string {
	for _, url := range urls {
		if url.Primary {
			if url.Href != nil {
				return string(*url.Href)
			}

			break
		}
	}

	if len(urls) > 0 && urls[0].Href != nil {
		return string(*urls[0].Href)
	}

	return ""
}

// ToTSV renders rows with a header line. Every line, the last included, ends
// with "\n".
func ToTSV(rows []Row) string {
	var b strings.Builder

	writeLine(&b, columns[:])

	for _, row := range rows {
		writeLine(&b, row[:])
	}

	return b.String()
}

func writeLine(b *strings.Builder, fields []string) {
	for i, field := range fields {
		if i > 0 {
			b.WriteByte('\t')
		}

		b.WriteString(quote(field))
	}

	b.WriteByte('\n')
}

// quote applies papaparse's unparse rules, so files match the TypeScript version's: quote
// fields with a tab, quote, line break or BOM, or edge spaces, and double inner quotes.
func quote(field string) string {
	escaped := strings.ReplaceAll(field, `"`, `""`)

	needsQuotes := strings.ContainsAny(escaped, "\t\"\r\n\ufeff") ||
		strings.HasPrefix(escaped, " ") || strings.HasSuffix(escaped, " ")
	if !needsQuotes {
		return escaped
	}

	return `"` + escaped + `"`
}

// JSONArray joins raw `op item get` documents into one array indented by two spaces,
// without re-encoding them, so key order, unknown fields and number formats survive.
func JSONArray(items []json.RawMessage) ([]byte, error) {
	var compact bytes.Buffer

	compact.WriteByte('[')

	for i, item := range items {
		if i > 0 {
			compact.WriteByte(',')
		}

		if err := json.Compact(&compact, item); err != nil {
			return nil, fmt.Errorf("item %d is not valid JSON: %w", i, err)
		}
	}

	compact.WriteByte(']')

	var out bytes.Buffer
	if err := json.Indent(&out, compact.Bytes(), "", "  "); err != nil {
		return nil, fmt.Errorf("indent backup JSON: %w", err)
	}

	return out.Bytes(), nil
}

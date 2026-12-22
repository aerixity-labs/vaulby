package export_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/export"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

const header = "Title\tUrl\tUsername\tPassword\tOTPAuth\tFavorite\tArchived\tTags\tNotes"

func decodeItem(t *testing.T, raw []byte) export.Item {
	t.Helper()

	var item export.Item
	require.NoError(t, json.Unmarshal(raw, &item))

	return item
}

func sampleWith(t *testing.T, edit func(map[string]any)) export.Item {
	t.Helper()

	item := testutil.SampleItemMap(t)
	edit(item)

	return decodeItem(t, testutil.MustJSON(t, item))
}

// Ported from tests/utils/csv.test.ts (flattenItemToCsvRow).
func TestFlatten(t *testing.T) {
	t.Parallel()

	sample := decodeItem(t, testutil.SampleItem())

	tests := []struct {
		name string
		item export.Item
		want export.Row
	}{
		{
			name: "extracts every column of the sample item",
			item: sample,
			want: export.Row{
				"My Login", "https://example.com", "user@example.com", "s3cret",
				"otpauth://totp/example?secret=ABC123", "true", "false", "work;important", "Some notes here",
			},
		},
		{
			name: "falls back to the first URL without a primary one",
			item: sampleWith(t, func(m map[string]any) {
				m["urls"] = []any{map[string]any{"label": "site", "primary": false, "href": "https://fallback.com"}}
			}),
			want: export.Row{
				"My Login", "https://fallback.com", "user@example.com", "s3cret",
				"otpauth://totp/example?secret=ABC123", "true", "false", "work;important", "Some notes here",
			},
		},
		{
			name: "returns empty strings for missing optional fields",
			item: sampleWith(t, func(m map[string]any) {
				m["fields"] = []any{}
				delete(m, "urls")
				delete(m, "tags")
				delete(m, "favorite")
			}),
			want: export.Row{"My Login", "", "", "", "", "false", "false", "", ""},
		},
		{
			name: "sets Favorite and Archived for an archived item",
			item: sampleWith(t, func(m map[string]any) {
				m["state"] = "ARCHIVED"
				m["favorite"] = false
			}),
			want: export.Row{
				"My Login", "https://example.com", "user@example.com", "s3cret",
				"otpauth://totp/example?secret=ABC123", "false", "true", "work;important", "Some notes here",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, export.Flatten(tt.item))
		})
	}
}

// Ported from tests/utils/csv.test.ts (itemsToCsv).
func TestToTSV(t *testing.T) {
	t.Parallel()

	t.Run("writes the header and one row per item", func(t *testing.T) {
		t.Parallel()

		tsv := export.ToTSV([]export.Row{export.Flatten(decodeItem(t, testutil.SampleItem()))})
		lines := strings.Split(strings.TrimSuffix(tsv, "\n"), "\n")

		require.Len(t, lines, 2)
		assert.Equal(t, header, lines[0])
		assert.Contains(t, lines[1], "My Login")
		assert.Contains(t, lines[1], "user@example.com")
		assert.Len(t, strings.Split(lines[1], "\t"), 9)
	})

	t.Run("writes the header only for no items", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, header+"\n", export.ToTSV(nil))
		assert.Equal(t, header+"\n", export.ToTSV([]export.Row{}))
	})
}

func TestToTSV_quoting(t *testing.T) {
	t.Parallel()

	// papaparse's unparse rules, with a tab delimiter.
	tests := []struct {
		name  string
		field string
		want  string
	}{
		{name: "plain", field: "plain", want: "plain"},
		{name: "empty", field: "", want: ""},
		{name: "inner space", field: "a b", want: "a b"},
		{name: "tab", field: "a\tb", want: "\"a\tb\""},
		{name: "quote is doubled", field: `say "hi"`, want: `"say ""hi"""`},
		{name: "line feed", field: "a\nb", want: "\"a\nb\""},
		{name: "carriage return", field: "a\rb", want: "\"a\rb\""},
		{name: "byte order mark", field: "\ufeffa", want: "\"\ufeffa\""},
		{name: "leading space", field: " a", want: `" a"`},
		{name: "trailing space", field: "a ", want: `"a "`},
		{name: "single space", field: " ", want: `" "`},
		{name: "comma and semicolon stay bare", field: "a,b;c", want: "a,b;c"},
		{name: "single quote stays bare", field: "it's", want: "it's"},
		{name: "line separator stays bare", field: "a\u2028b", want: "a\u2028b"},
		{name: "leading tab", field: "\ta", want: "\"\ta\""},
		{name: "emoji", field: "🔐 vault", want: "🔐 vault"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			row := export.Row{tt.field}
			want := header + "\n" + tt.want + strings.Repeat("\t", 8) + "\n"
			assert.Equal(t, want, export.ToTSV([]export.Row{row}))
		})
	}
}

func TestText_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	// JavaScript's String(value), as papaparse applied it to each cell.
	tests := []struct {
		name string
		json string
		want export.Text
	}{
		{name: "string", json: `"abc"`, want: "abc"},
		{name: "escaped string", json: `"a\u003cb\n"`, want: "a<b\n"},
		{name: "null", json: `null`, want: ""},
		{name: "true", json: `true`, want: "true"},
		{name: "false", json: `false`, want: "false"},
		{name: "integer", json: `42`, want: "42"},
		{name: "trailing zero", json: `1.50`, want: "1.5"},
		{name: "exponent integer", json: `1E3`, want: "1000"},
		{name: "negative zero", json: `-0`, want: "0"},
		{name: "1e21 switches to exponent", json: `1e21`, want: "1e+21"},
		{name: "1e20 stays plain", json: `1e20`, want: "100000000000000000000"},
		{name: "1e-7 switches to exponent", json: `0.0000001`, want: "1e-7"},
		{name: "1e-6 stays plain", json: `0.000001`, want: "0.000001"},
		{name: "mantissa with exponent", json: `1.25e-10`, want: "1.25e-10"},
		{name: "shortest round trip", json: `0.30000000000000004`, want: "0.30000000000000004"},
		{name: "overflow", json: `1e400`, want: "Infinity"},
		{name: "negative overflow", json: `-1e400`, want: "-Infinity"},
		{name: "underflow", json: `1e-400`, want: "0"},
		{name: "array", json: `["a",1,null,true,["b","c"]]`, want: "a,1,,true,b,c"},
		{name: "empty array", json: `[]`, want: ""},
		{name: "object", json: `{"a":1}`, want: "[object Object]"},
		{name: "array holding an object", json: `[{"a":1},2]`, want: "[object Object],2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got export.Text
			require.NoError(t, json.Unmarshal([]byte(tt.json), &got))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTruthy_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		json string
		want bool
	}{
		{`true`, true},
		{`false`, false},
		{`null`, false},
		{`0`, false},
		{`-0`, false},
		{`0.0`, false},
		{`1`, true},
		{`-1.5`, true},
		{`""`, false},
		{`"false"`, true},
		{`"0"`, true},
		{`[]`, true},
		{`{}`, true},
	}

	for _, tt := range tests {
		t.Run(tt.json, func(t *testing.T) {
			t.Parallel()

			var got export.Truthy
			require.NoError(t, json.Unmarshal([]byte(tt.json), &got))
			assert.Equal(t, tt.want, bool(got))
		})
	}
}

func TestExact_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		json string
		want export.Exact
	}{
		{`"ARCHIVED"`, "ARCHIVED"}, {`null`, ""}, {`1`, ""}, {`true`, ""}, {`["ARCHIVED"]`, ""}, {`{}`, ""},
	}

	for _, tt := range tests {
		t.Run(tt.json, func(t *testing.T) {
			t.Parallel()

			var got export.Exact
			require.NoError(t, json.Unmarshal([]byte(tt.json), &got))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestJSONArray(t *testing.T) {
	t.Parallel()

	t.Run("keeps key order, unknown fields and number literals", func(t *testing.T) {
		t.Parallel()

		raw := []json.RawMessage{
			json.RawMessage(`{"z":1,"a":{"unknown":[1.50,true]},"title":"x"}`),
			json.RawMessage("{\n  \"b\": \"\\u003c\",\n  \"a\": []\n}"),
		}

		got, err := export.JSONArray(raw)
		require.NoError(t, err)

		want := `[
  {
    "z": 1,
    "a": {
      "unknown": [
        1.50,
        true
      ]
    },
    "title": "x"
  },
  {
    "b": "\u003c",
    "a": []
  }
]`
		assert.Equal(t, want, string(got))
	})

	t.Run("writes [] for no items", func(t *testing.T) {
		t.Parallel()

		for _, items := range [][]json.RawMessage{nil, {}} {
			got, err := export.JSONArray(items)
			require.NoError(t, err)
			assert.Equal(t, "[]", string(got))
		}
	})

	t.Run("rejects invalid JSON", func(t *testing.T) {
		t.Parallel()

		_, err := export.JSONArray([]json.RawMessage{json.RawMessage(`{}`), json.RawMessage(`{"a":`)})
		require.ErrorContains(t, err, "item 1 is not valid JSON")
	})
}

type exportCase struct {
	Name      string   `json:"name"`
	Raw       []string `json:"raw"`
	Canonical bool     `json:"canonical"`
}

func parityCases(t *testing.T) []exportCase {
	t.Helper()

	var cases []exportCase
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "cases.json"), &cases)
	require.NotEmpty(t, cases)

	return cases
}

func golden(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "parity", name))
	require.NoError(t, err)

	return string(data)
}

// The goldens are the TypeScript itemsToCsv output for the same raw items
// (generated from the TypeScript implementation before it was removed; now frozen). They must match byte for byte.
func TestToTSV_parity(t *testing.T) {
	t.Parallel()

	for _, c := range parityCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()

			rows := make([]export.Row, len(c.Raw))
			for i, raw := range c.Raw {
				rows[i] = export.Flatten(decodeItem(t, []byte(raw)))
			}

			assert.Equal(t, golden(t, c.Name+".tsv"), export.ToTSV(rows))
		})
	}
}

// TypeScript re-serialized items with JSON.stringify(items, null, 2); Go keeps op's raw text.
// The bytes match for JSON already in that form; otherwise only the JSON value matches.
func TestJSONArray_parity(t *testing.T) {
	t.Parallel()

	for _, c := range parityCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()

			raw := make([]json.RawMessage, len(c.Raw))
			for i, r := range c.Raw {
				raw[i] = json.RawMessage(r)
			}

			got, err := export.JSONArray(raw)
			require.NoError(t, err)

			want := golden(t, c.Name+".backup.json")
			if c.Canonical {
				assert.Equal(t, want, string(got))
			} else {
				assert.NotEqual(t, want, string(got), "case is meant to show the raw-text difference")
				assert.JSONEq(t, want, string(got))
			}
		})
	}
}

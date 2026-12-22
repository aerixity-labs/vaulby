package jscompat_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aerixity-labs/vaulby/internal/jscompat"
)

func TestTrim(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, in, want string
	}{
		{name: "ASCII white space", in: " \t\n\v\f\r x \r\n", want: "x"},
		{name: "no-break space", in: "\u00a0x\u00a0", want: "x"},
		{name: "byte order mark", in: "\ufeffx", want: "x"},
		{name: "line and paragraph separators", in: "\u2028x\u2029", want: "x"},
		{name: "space separators", in: "\u1680\u2000\u200a\u202f\u205f\u3000x", want: "x"},
		{name: "next line is kept", in: "\u0085x", want: "\u0085x"},
		{name: "zero width space is kept", in: "\u200bx", want: "\u200bx"},
		{name: "Mongolian vowel separator is kept", in: "\u180ex", want: "\u180ex"},
		{name: "inner white space is kept", in: " a b ", want: "a b"},
		{name: "empty", in: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, jscompat.Trim(tt.in))
		})
	}
}

func TestToLower(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "abc", jscompat.ToLower("ABC"))
	assert.Equal(t, "i\u0307stanbul", jscompat.ToLower("\u0130stanbul"))
	assert.Equal(t, "k", jscompat.ToLower("\u212a"))
	assert.Equal(t, "straße", jscompat.ToLower("STRAßE"))
}

func TestParseNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"", 0, true},
		{"  ", 0, true},
		{"14", 14, true},
		{" 14 ", 14, true},
		{"+7", 7, true},
		{"-5", -5, true},
		{"1.5", 1.5, true},
		{".5", 0.5, true},
		{"7.", 7, true},
		{"1e1", 10, true},
		{"1E-1", 0.1, true},
		{"0x10", 16, true},
		{"0X1f", 31, true},
		{"0o17", 15, true},
		{"0b11", 3, true},
		{"Infinity", math.Inf(1), true},
		{"-Infinity", math.Inf(-1), true},
		{"1e400", math.Inf(1), true},
		{"\u00a07\u00a0", 7, true},
		{"abc", 0, false},
		{"7days", 0, false},
		{".", 0, false},
		{"1_000", 0, false},
		{"0x", 0, false},
		{"0x1p4", 0, false},
		{"-0x10", 0, false},
		{"0x-1", 0, false},
		{"0b2", 0, false},
		{"inf", 0, false},
		{"NaN", 0, false},
		{"\u00857", 0, false},
	}

	for _, tt := range tests {
		t.Run(strconv.Quote(tt.in), func(t *testing.T) {
			t.Parallel()

			got, ok := jscompat.ParseNumber(tt.in)
			assert.Equal(t, tt.ok, ok)
			assert.InDelta(t, tt.want, got, 0)
		})
	}
}

func TestFormatNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{42, "42"},
		{-12.75, "-12.75"},
		{1.5, "1.5"},
		{0.30000000000000004, "0.30000000000000004"},
		{1e20, "100000000000000000000"},
		{123456789012345680000, "123456789012345680000"},
		{1e21, "1e+21"},
		{1.5e300, "1.5e+300"},
		{0.000001, "0.000001"},
		{0.0000015, "0.0000015"},
		{1e-7, "1e-7"},
		{-2.5e-8, "-2.5e-8"},
		{5e-324, "5e-324"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
		{math.Inf(1), "Infinity"},
		{math.Inf(-1), "-Infinity"},
		{math.NaN(), "NaN"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, jscompat.FormatNumber(tt.in))
		})
	}
}

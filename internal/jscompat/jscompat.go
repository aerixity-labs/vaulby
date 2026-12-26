// Package jscompat reproduces the JavaScript string and number semantics the TypeScript
// version relied on, so files, folder names and settings stay identical.
package jscompat

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// isSpace is JavaScript white space or a line terminator, what trim and Number() strip.
// Unlike unicode.IsSpace it includes U+FEFF and excludes U+0085.
func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	default:
		return r >= 0x2000 && r <= 0x200A
	}
}

// Trim is String.prototype.trim.
func Trim(s string) string {
	return strings.TrimFunc(s, isSpace)
}

// ToLower is String.prototype.toLowerCase for the characters Go maps
// differently: U+0130 (İ) lowers to "i" plus a combining dot above, not "i".
func ToLower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "\u0130", "i\u0307"))
}

var decimalLiteral = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)

// ParseNumber is Number(string). ok is false where JavaScript yields NaN. An
// empty or blank string is 0, as in JavaScript.
func ParseNumber(s string) (n float64, ok bool) {
	s = Trim(s)

	switch s {
	case "":
		return 0, true
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}

	if len(s) > 2 && s[0] == '0' {
		if base := radix(s[1]); base != 0 {
			return parseRadix(s[2:], base)
		}
	}

	if !decimalLiteral.MatchString(s) {
		return 0, false
	}

	// Out-of-range literals still carry ±Inf or 0, which is what JavaScript yields.
	n, _ = strconv.ParseFloat(s, 64)

	return n, true
}

func radix(prefix byte) int {
	switch prefix {
	case 'x', 'X':
		return 16
	case 'o', 'O':
		return 8
	case 'b', 'B':
		return 2
	default:
		return 0
	}
}

func parseRadix(digits string, base int) (float64, bool) {
	// big.Int accepts a sign; JavaScript does not after a radix prefix.
	if digits[0] == '+' || digits[0] == '-' {
		return 0, false
	}

	n, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return 0, false
	}

	f, _ := new(big.Float).SetInt(n).Float64()

	return f, true
}

// FormatNumber is Number.prototype.toString(): shortest round-trip digits, plain for
// 1e-7 < |n| < 1e21 and in exponent notation ("1e+21", "1e-7") outside it.
func FormatNumber(n float64) string {
	switch {
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case n == 0:
		return "0"
	case n < 0:
		return "-" + formatPositive(-n)
	default:
		return formatPositive(n)
	}
}

func formatPositive(n float64) string {
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(n, 'e', -1, 64), "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	exp, _ := strconv.Atoi(exponent)

	// JavaScript's algorithm: the value is 0.digits × 10^point.
	point, k := exp+1, len(digits)

	switch {
	case k <= point && point <= 21:
		return digits + strings.Repeat("0", point-k)
	case 0 < point && point <= 21:
		return digits[:point] + "." + digits[point:]
	case -6 < point && point <= 0:
		return "0." + strings.Repeat("0", -point) + digits
	}

	out := digits[:1]
	if k > 1 {
		out += "." + digits[1:]
	}

	if point-1 >= 0 {
		return out + "e+" + strconv.Itoa(point-1)
	}

	return out + "e-" + strconv.Itoa(1-point)
}

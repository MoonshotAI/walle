package walle

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// A JSON decimal without insignificant zeros. point is the number of digits
// before the decimal point. Keeping the exponent separate also makes rounding
// inputs such as 1e-1000000000 independent of the magnitude of the exponent.
type boundDecimal struct {
	digits   string
	point    big.Int
	negative bool
}

func splitBound(text string) boundDecimal {
	var d boundDecimal
	text, d.negative = strings.CutPrefix(text, "-")
	if i := strings.IndexAny(text, "Ee"); i >= 0 {
		d.point.SetString(text[i+1:], 10)
		text = text[:i]
	}
	whole, fraction, _ := strings.Cut(text, ".")
	digits := whole + fraction
	significant := strings.TrimLeft(digits, "0")
	d.digits = strings.TrimRight(significant, "0")
	if d.digits == "" {
		d.negative = false
		d.point.SetInt64(0)
		return d
	}
	d.point.Add(&d.point, big.NewInt(int64(len(significant)-len(fraction))))
	return d
}

func (d boundDecimal) cmp(other boundDecimal) int {
	if d.negative != other.negative {
		if d.negative {
			return -1
		}
		return 1
	}
	var order int
	if d.digits == "" || other.digits == "" {
		order = strings.Compare(d.digits, other.digits)
	} else {
		order = d.point.Cmp(&other.point)
		if order == 0 {
			order = strings.Compare(d.digits, other.digits)
		}
	}
	if d.negative {
		return -order
	}
	return order
}

func (d boundDecimal) fractional() bool {
	return d.digits != "" && d.point.Cmp(big.NewInt(int64(len(d.digits)))) < 0
}

// integerBound rounds a fractional decimal toward +infinity for minimum,
// or -infinity for maximum, before any conversion to float64.
func (d boundDecimal) integerBound(lower bool) any {
	var magnitude big.Int
	if d.point.Sign() > 0 {
		magnitude.SetString(d.digits[:d.point.Int64()], 10)
	}
	if lower != d.negative {
		magnitude.Add(&magnitude, big.NewInt(1))
	}
	if d.negative {
		magnitude.Neg(&magnitude)
	}
	n := json.Number(magnitude.String())
	f, _ := n.Float64()
	return preserveBound(n, f)
}

func preserveBound(n json.Number, f float64) any {
	// Keep the usual float64 map representation whenever marshaling it would
	// reproduce the input value. The original decimal is needed otherwise.
	text := strconv.FormatFloat(f, 'g', -1, 64)
	if string(n) == text || splitBound(string(n)).cmp(splitBound(text)) == 0 {
		return f
	}
	return n
}

// Range validation and its repair callback must agree about type arrays.
func boundSchemaType(value any) string {
	switch t := value.(type) {
	case string:
		return t
	case SchemaList:
		if len(t) == 1 {
			name, _ := t[0].(string)
			return name
		}
		if slices.Contains(t, Integer) {
			return Integer
		}
	}
	return ""
}

// Bound values decoded from a schema are either float64 or a retained literal.
func schemaBoundFloat(value any) (float64, bool) {
	if n, ok := value.(json.Number); ok {
		f, err := n.Float64()
		return f, err == nil
	}
	f, ok := value.(float64)
	return f, ok
}

// Direct validation historically decoded JSON numbers as float64. Keep exact
// tokens for Canonical without turning their extra digits into new errors.
func validationBound(value any, canonical bool) any {
	if !canonical {
		if n, ok := value.(json.Number); ok {
			if f, err := n.Float64(); err == nil {
				return f
			}
		}
	}
	return value
}

func fractionalIntegerBound(value any, f float64) bool {
	if n, ok := value.(json.Number); ok {
		return splitBound(string(n)).fractional()
	}
	return math.Trunc(f) != f && !math.IsNaN(f)
}

func boundText(v any, f float64) string {
	if n, ok := v.(json.Number); ok {
		return string(n)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func compareBounds(a, b any) (int, bool) {
	x, okA := numericValue(a)
	y, okB := numericValue(b)
	if !okA || !okB {
		return 0, false
	}
	if x < y {
		return -1, true
	}
	if x > y {
		return 1, true
	}
	_, exactA := a.(json.Number)
	_, exactB := b.(json.Number)
	if !exactA && !exactB {
		return 0, true
	}
	return splitBound(boundText(a, x)).cmp(splitBound(boundText(b, y))), true
}

// Counts outside C++ int range have no portable conversion. Keep their
// original token: native JSON distinguishes floating-point and integer input.
func outsideNativeCount(f float64) bool {
	count := math.Trunc(f)
	return count < math.MinInt32 || count > math.MaxInt32
}

// effectiveCount mirrors Enforcer's conversion and negative-limit defaults.
// The original JSON spelling determines whether a large count is read as
// an integer or a double. Do not rewrite out-of-range literals with this value.
func effectiveCount(value any, lower bool) (int32, bool) {
	n, ok := nativeCount(value)
	if !ok || n >= 0 {
		return n, ok
	}
	if lower {
		return 0, true
	}
	return math.MaxInt32, true
}

// nativeCount mirrors get<int>(). Narrow integer literals directly so counts
// above 2^53 do not lose their low bits in a float64 conversion.
func nativeCount(value any) (int32, bool) {
	switch n := value.(type) {
	case int:
		return int32(n), true
	case int64:
		return int32(n), true
	case float32, float64:
		// Match the JSON spelling emitted for a hand-built Go schema.
		if f, ok := numericValue(n); ok && !outsideNativeCount(f) {
			return int32(f), true
		}
		raw, err := json.Marshal(n)
		if err != nil {
			return 0, false
		}
		value = json.Number(raw)
	}
	if n, ok := value.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return int32(i), true
		}
		if u, err := strconv.ParseUint(string(n), 10, 64); err == nil {
			return int32(u), true
		}
	}
	// Decimal and exponent literals follow the target's floating-point conversion.
	f, ok := numericValue(value)
	return int32(f), ok
}

// Enforcer ignores conflicting item limits after converting both counts.
func arrayRequiresItems(node SchemaDict, canonical bool) bool {
	if !canonical {
		// Direct validation only followed items for a positive input minimum.
		// A negative literal can narrow to a positive native count.
		lower, ok := schemaBoundFloat(node[MinItems])
		if !ok || lower <= 0 {
			return false
		}
	}
	lo, ok := effectiveCount(node[MinItems], true)
	if !ok || lo == 0 {
		return false
	}
	hi, ok := effectiveCount(node[MaxItems], false)
	return !ok || lo <= hi
}

// JSON numbers in instance data (including enum and default) keep their
// historical float64 representation. Schema minimum/maximum
// and out-of-range native counts need their original numeric tokens.
type jsonPosition int

const (
	instanceValue jsonPosition = iota
	schemaObject
	schemaTable
)

// A local pointer can name a schema under any container, even an array or a
// custom key. Mark the decoded objects before converting any numeric tokens.
func localRefTargets(root SchemaDict) map[uintptr]bool {
	var targets map[uintptr]bool
	for _, ref := range collectRefs(root) {
		if !isHoistableRef(ref) {
			continue
		}
		if target, ok := resolvePointer(root, strings.TrimPrefix(ref, "#/")); ok {
			if targets == nil {
				targets = make(map[uintptr]bool)
			}
			targets[reflect.ValueOf(target).Pointer()] = true
		}
	}
	return targets
}

func convertDecodedNumbers(v any, pos jsonPosition, targets map[uintptr]bool) (any, error) {
	switch obj := v.(type) {
	case json.Number:
		return obj.Float64()
	case SchemaList:
		for i, item := range obj {
			value, err := convertDecodedNumbers(item, pos, targets)
			if err != nil {
				return nil, err
			}
			obj[i] = value
		}
	case SchemaDict:
		if pos == instanceValue && targets != nil && targets[reflect.ValueOf(obj).Pointer()] {
			pos = schemaObject
		}
		for key, item := range obj {
			child := instanceValue
			if pos == schemaTable {
				child = schemaObject
			} else if pos == schemaObject {
				switch key {
				case Minimum, Maximum, MinItems, MaxItems, MinLength, MaxLength:
					if n, ok := item.(json.Number); ok {
						f, err := n.Float64()
						if err != nil {
							return nil, err
						}
						switch {
						case key == Minimum || key == Maximum:
							obj[key] = preserveBound(n, f)
						case outsideNativeCount(f):
							obj[key] = n
						default:
							obj[key] = f
						}
						continue
					}
				case Properties, Defs:
					child = schemaTable
				case Items, AdditionalProperties, AnyOf:
					child = schemaObject
				}
			}
			value, err := convertDecodedNumbers(item, child, targets)
			if err != nil {
				return nil, err
			}
			obj[key] = value
		}
	}
	return v, nil
}

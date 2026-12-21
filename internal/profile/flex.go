package profile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// flexInt accepts a JSON number, a numeric string, null, or a little-endian
// byte array (REG_BINARY values serialised by PowerShell).
type flexInt struct {
	Value int64
	Valid bool
}

func (f *flexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*f = flexInt{}
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	switch b[0] {
	case '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil
		}
		*f = flexInt{Value: v, Valid: true}
		return nil
	case '{':
		// A PSObject that PowerShell serialised as an object: use its
		// "value"/"Value" member if numeric, otherwise treat as missing.
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			return nil
		}
		for _, k := range []string{"value", "Value"} {
			if inner, ok := m[k]; ok {
				var x flexInt
				if err := x.UnmarshalJSON(inner); err == nil {
					*f = x
				}
				return nil
			}
		}
		return nil
	case '[':
		var arr []float64
		if err := json.Unmarshal(b, &arr); err != nil {
			return nil
		}
		if len(arr) == 0 || len(arr) > 8 {
			return nil
		}
		var v uint64
		for i, x := range arr {
			if x < 0 || x > 255 {
				return nil
			}
			v |= uint64(x) << (8 * uint(i))
		}
		if v > math.MaxInt64 {
			return nil
		}
		*f = flexInt{Value: int64(v), Valid: true}
		return nil
	default:
		var n json.Number
		if err := json.Unmarshal(b, &n); err != nil {
			return fmt.Errorf("flexInt: %w", err)
		}
		if v, err := n.Int64(); err == nil {
			*f = flexInt{Value: v, Valid: true}
			return nil
		}
		fv, err := n.Float64()
		if err != nil || fv > math.MaxInt64 || fv < math.MinInt64 {
			return nil
		}
		*f = flexInt{Value: int64(fv), Valid: true}
		return nil
	}
}

// flexString accepts a JSON string, number, bool or null.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(strings.TrimSpace(s))
		return nil
	}
	*f = flexString(strings.TrimSpace(string(b)))
	return nil
}

// decodeList decodes a value that PowerShell's ConvertTo-Json emits either as
// a single object or as an array of objects.
func decodeList[T any](raw json.RawMessage) ([]T, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if raw[0] == '{' {
		// Windows PowerShell 5.1 can serialise a PSObject-wrapped array as
		// {"value":[...],"Count":n}; unwrap that form first.
		var wrapped struct {
			Value json.RawMessage `json:"value"`
			Count *int            `json:"Count"`
		}
		if json.Unmarshal(raw, &wrapped) == nil && wrapped.Count != nil &&
			len(bytes.TrimSpace(wrapped.Value)) > 0 && bytes.TrimSpace(wrapped.Value)[0] == '[' {
			var many []T
			if err := json.Unmarshal(wrapped.Value, &many); err != nil {
				return nil, err
			}
			return many, nil
		}
		var one T
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, err
		}
		return []T{one}, nil
	}
	var many []T
	if err := json.Unmarshal(raw, &many); err != nil {
		return nil, err
	}
	return many, nil
}

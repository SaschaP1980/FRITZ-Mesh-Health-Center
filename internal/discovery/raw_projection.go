package discovery

import (
	"bytes"
	"encoding/json"
	"sort"
)

// decodeRawProjection retains the last-value and sorted-key behavior of
// Marshal(rawObject) followed by Unmarshal. RawMessage values originated from
// a successful JSON decode. Construct only the object envelope on the fast
// path; unusual keys or values use the original canonical encoder.
func decodeRawProjection(m rawObject, out any) error {
	keys := make([]string, 0, len(m))
	size := 2
	for k, v := range m {
		for _, c := range k {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				return decodeRawProjectionLegacy(m, out)
			}
		}
		// Marshal escapes HTML and compacts RawMessage. Preserve exact
		// behavior for strings, whitespace and unusual Unicode.
		if len(v) == 0 || bytes.ContainsAny(v, "<>& \t\r\n\u2028\u2029") {
			return decodeRawProjectionLegacy(m, out)
		}
		keys = append(keys, k)
		size += len(k) + len(v) + 4
	}
	if m == nil {
		return decodeRawProjectionLegacy(m, out)
	}
	sort.Strings(keys)
	raw := make([]byte, 0, size)
	raw = append(raw, '{')
	for i, k := range keys {
		if i != 0 {
			raw = append(raw, ',')
		}
		raw = append(raw, '"')
		raw = append(raw, k...)
		raw = append(raw, '"', ':')
		raw = append(raw, m[k]...)
	}
	raw = append(raw, '}')
	return json.Unmarshal(raw, out)
}

func decodeRawProjectionLegacy(m rawObject, out any) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

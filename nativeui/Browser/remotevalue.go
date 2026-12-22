package Browser

import (
	"bytes"
	"encoding/json"
	"errors"
)

type remoteValue struct {
	Type       string          `json:"type"`
	Value      json.RawMessage `json:"value"`
	InternalID string          `json:"internalId"`
}

// remoteToJSON converts a WebDriver BiDi RemoteValue to the JSON that
// evalResult expects. Unrepresentable values become null.
func remoteToJSON(raw json.RawMessage) (string, error) {
	var v remoteValue
	if err := json.Unmarshal(raw, &v); err != nil {
		return "null", nil
	}
	c := &remoteConverter{memo: map[string]string{}, stack: map[string]bool{}}
	var buf bytes.Buffer
	if err := c.write(&buf, v); err != nil {
		return "null", err
	}
	return buf.String(), nil
}

// remoteConverter renders RemoteValues, remembering those that BiDi
// serializes once by internalId and refers to later without a value.
type remoteConverter struct {
	memo  map[string]string
	stack map[string]bool
}

func (c *remoteConverter) write(buf *bytes.Buffer, v remoteValue) error {
	if v.InternalID != "" && len(v.Value) == 0 {
		if c.stack[v.InternalID] {
			buf.WriteString("null") // a cycle
			return nil
		}
		if rendered, ok := c.memo[v.InternalID]; ok {
			buf.WriteString(rendered)
			return nil
		}
		buf.WriteString("null")
		return nil
	}
	switch v.Type {
	case "string", "bigint", "date":
		buf.Write(v.Value)
	case "number":
		if len(v.Value) > 0 && v.Value[0] == '"' {
			var s string
			if err := json.Unmarshal(v.Value, &s); err != nil {
				buf.WriteString("null")
				return nil
			}
			switch s {
			case "Infinity", "-Infinity", "NaN":
				buf.WriteString("null")
			case "-0":
				buf.WriteString("0")
			default:
				buf.WriteString(s)
			}
			return nil
		}
		buf.Write(v.Value)
	case "boolean":
		buf.Write(v.Value)
	case "array", "set":
		var items []json.RawMessage
		if err := json.Unmarshal(v.Value, &items); err != nil {
			buf.WriteString("[]")
			return nil
		}
		start := buf.Len()
		c.begin(v)
		buf.WriteByte('[')
		for i, item := range items {
			if i > 0 {
				buf.WriteByte(',')
			}
			var rv remoteValue
			if err := json.Unmarshal(item, &rv); err != nil {
				buf.WriteString("null")
				continue
			}
			c.write(buf, rv)
		}
		buf.WriteByte(']')
		c.end(v, buf, start)
	case "object", "map":
		var pairs [][2]json.RawMessage
		if err := json.Unmarshal(v.Value, &pairs); err != nil {
			buf.WriteString("{}")
			return nil
		}
		start := buf.Len()
		c.begin(v)
		buf.WriteByte('{')
		wrote := false
		for _, pair := range pairs {
			key, err := remoteKey(pair[0])
			if err != nil {
				continue
			}
			if wrote {
				buf.WriteByte(',')
			}
			wrote = true
			buf.Write(key)
			buf.WriteByte(':')
			var rv remoteValue
			if err := json.Unmarshal(pair[1], &rv); err != nil {
				buf.WriteString("null")
				continue
			}
			c.write(buf, rv)
		}
		buf.WriteByte('}')
		c.end(v, buf, start)
	default: // undefined, null, node, function, symbol, ...
		buf.WriteString("null")
	}
	return nil
}

func (c *remoteConverter) begin(v remoteValue) {
	if v.InternalID != "" {
		c.stack[v.InternalID] = true
	}
}

func (c *remoteConverter) end(v remoteValue, buf *bytes.Buffer, start int) {
	if v.InternalID != "" {
		delete(c.stack, v.InternalID)
		c.memo[v.InternalID] = buf.String()[start:]
	}
}

// remoteKey renders a mapping key as a JSON string. A key is either a
// plain JSON string or a RemoteValue.
func remoteKey(raw json.RawMessage) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		return json.Marshal(s)
	}
	var v remoteValue
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	switch v.Type {
	case "string", "date":
		return v.Value, nil
	case "number", "bigint", "boolean":
		if len(v.Value) > 0 && v.Value[0] == '"' {
			return v.Value, nil
		}
		return json.Marshal(string(v.Value))
	default:
		return nil, errors.New("unrepresentable key")
	}
}

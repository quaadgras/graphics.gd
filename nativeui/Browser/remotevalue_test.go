package Browser

import (
	"encoding/json"
	"testing"
)

func TestRemoteToJSON(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{`{"type":"string","value":"hi"}`, `"hi"`},
		{`{"type":"number","value":1}`, `1`},
		{`{"type":"number","value":"Infinity"}`, `null`},
		{`{"type":"number","value":"NaN"}`, `null`},
		{`{"type":"number","value":"-0"}`, `0`},
		{`{"type":"boolean","value":true}`, `true`},
		{`{"type":"undefined"}`, `null`},
		{`{"type":"null"}`, `null`},
		{`{"type":"bigint","value":"10"}`, `"10"`},
		{`{"type":"date","value":"1970-01-01T00:00:00.000Z"}`, `"1970-01-01T00:00:00.000Z"`},
		{`{"type":"array","value":[{"type":"number","value":1},{"type":"string","value":"x"}]}`, `[1,"x"]`},
		{`{"type":"object","value":[["a",{"type":"number","value":1}],["c",{"type":"undefined"}]]}`, `{"a":1,"c":null}`},
		{`{"type":"map","value":[["k",{"type":"number","value":1}]]}`, `{"k":1}`},
		{`{"type":"set","value":[{"type":"number","value":2}]}`, `[2]`},
		{`{"type":"node","value":{}}`, `null`},
	}
	for _, c := range cases {
		got, _ := remoteToJSON(json.RawMessage(c.in))
		if got != c.want {
			t.Errorf("remoteToJSON(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestRemoteToJSONInternalID(t *testing.T) {
	// A repeated object is serialized once; later references carry
	// only internalId.
	got, _ := remoteToJSON(json.RawMessage(`{"type":"array","value":[{"type":"object","internalId":"1","value":[["x",{"type":"number","value":1}]]},{"type":"object","internalId":"1"}]}`))
	if got != `[{"x":1},{"x":1}]` {
		t.Errorf("repeated: got %s", got)
	}
	// A cycle renders null for the inner reference.
	got, _ = remoteToJSON(json.RawMessage(`{"type":"object","internalId":"1","value":[["self",{"type":"object","internalId":"1"}]]}`))
	if got != `{"self":null}` {
		t.Errorf("cycle: got %s", got)
	}
}

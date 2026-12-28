package models

import "testing"

func TestCoerceValueForColumn(t *testing.T) {
	cases := []struct {
		v     interface{}
		ctype string
		want  interface{}
	}{
		{int64(0), "BOOL", false},
		{int64(1), "BOOL", true},
		{[]byte("1"), "BOOLEAN", true},
		{true, "BIGINT", int64(1)},
		{[]byte("42"), "INT4", int64(42)},
		{int64(1), "NUMERIC", int64(1)},
		{"", "JSON", "[]"},
		{[]byte(`{"a":1}`), "JSONB", `{"a":1}`},
		{[]byte("hello"), "TEXT", "hello"},
		{[]byte{0x00, 0x01}, "BYTEA", []byte{0x00, 0x01}},
	}
	for _, tc := range cases {
		got := coerceValueForColumn(tc.v, tc.ctype)
		if w, ok := tc.want.([]byte); ok {
			g, ok := got.([]byte)
			if !ok || string(g) != string(w) {
				t.Errorf("coerce(%v,%s)=%v, want %v", tc.v, tc.ctype, got, tc.want)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("coerce(%v,%s)=%v (%T), want %v (%T)", tc.v, tc.ctype, got, got, tc.want, tc.want)
		}
	}
}

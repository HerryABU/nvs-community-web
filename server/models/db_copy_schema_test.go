package models

import "testing"

func TestMapGenericSQLType(t *testing.T) {
	cases := []struct{ raw, driver, want string }{
		{"boolean", "postgres", "BOOLEAN"},
		{"bool", "mysql", "TINYINT(1)"},
		{"numeric", "postgres", "DOUBLE PRECISION"},
		{"integer", "sqlite", "BIGINT"},
		{"decimal(10,2)", "postgres", "DOUBLE PRECISION"},
		{"varchar(64)", "mysql", "TEXT"},
		{"datetime", "postgres", "TIMESTAMP"},
		{"blob", "postgres", "BYTEA"},
	}
	for _, tc := range cases {
		if got := mapGenericSQLType(tc.raw, tc.driver); got != tc.want {
			t.Errorf("mapGenericSQLType(%q,%q)=%q, want %q", tc.raw, tc.driver, got, tc.want)
		}
	}
}

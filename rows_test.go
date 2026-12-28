//go:build go1.10
// +build go1.10

package instrumentedsql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"testing"
)

type resultSetDriver struct{}

func (resultSetDriver) Open(string) (driver.Conn, error) { return resultSetConn{}, nil }

type resultSetConn struct{ driver.Conn }

func (resultSetConn) Close() error { return nil }

func (resultSetConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &testResultSets{}, nil
}

type testResultSets struct {
	set  int64
	read bool
}

func (*testResultSets) Columns() []string { return []string{"n"} }
func (*testResultSets) Close() error      { return nil }

func (r *testResultSets) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	dest[0] = r.set
	r.read = true
	return nil
}

func (r *testResultSets) HasNextResultSet() bool { return r.set == 0 }

func (r *testResultSets) NextResultSet() error {
	if !r.HasNextResultSet() {
		return io.EOF
	}
	r.set++
	r.read = false
	return nil
}

func TestQueryContextMultipleResultSets(t *testing.T) {
	connector, err := WrapDriver(resultSetDriver{}).OpenConnector("")
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "SELECT 0; SELECT 1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	for want := 0; want < 2; want++ {
		if want > 0 && !rows.NextResultSet() {
			t.Fatalf("missing second result set: %v", rows.Err())
		}
		if !rows.Next() {
			t.Fatalf("missing row in set %d: %v", want, rows.Err())
		}
		var got int
		if err := rows.Scan(&got); err != nil || got != want {
			t.Fatalf("scan: got %d, %v, want %d", got, err, want)
		}
		if rows.Next() {
			t.Fatal("unexpected extra row")
		}
	}
	if rows.NextResultSet() || rows.Err() != nil {
		t.Fatalf("expected end of results, got %v", rows.Err())
	}
}

func TestSingleResultSet(t *testing.T) {
	// Expose only the required driver.Rows methods.
	rows := wrappedRows{parent: struct{ driver.Rows }{&testResultSets{}}}
	if rows.HasNextResultSet() || rows.NextResultSet() != io.EOF {
		t.Fatal("expected no further results for a single-set driver")
	}
}

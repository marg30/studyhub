// Package pq is a deliberately small database/sql driver over the system's
// libpq, so StudyHub builds without third-party Go modules. To move to pgx,
// change the import and the driver name passed to sql.Open.
//
// Limits: parameters and results use the text format, and a running query is
// bounded by statement_timeout, not by context cancellation.
package pq

/*
#cgo LDFLAGS: -l:libpq.so.5
#include <stdlib.h>

// Declared here so that libpq development headers are not required.
typedef struct pg_conn PGconn;
typedef struct pg_result PGresult;
extern PGconn *PQconnectdb(const char *conninfo);
extern int PQstatus(const PGconn *conn);
extern char *PQerrorMessage(const PGconn *conn);
extern void PQfinish(PGconn *conn);
extern PGresult *PQexec(PGconn *conn, const char *query);
extern PGresult *PQexecParams(PGconn *conn, const char *command, int nParams,
	const unsigned int *paramTypes, const char *const *paramValues,
	const int *paramLengths, const int *paramFormats, int resultFormat);
extern int PQresultStatus(const PGresult *res);
extern char *PQresultErrorMessage(const PGresult *res);
extern char *PQresultErrorField(const PGresult *res, int fieldcode);
extern int PQntuples(const PGresult *res);
extern int PQnfields(const PGresult *res);
extern char *PQfname(const PGresult *res, int column);
extern unsigned int PQftype(const PGresult *res, int column);
extern char *PQgetvalue(const PGresult *res, int row, int column);
extern int PQgetisnull(const PGresult *res, int row, int column);
extern char *PQcmdTuples(PGresult *res);
extern void PQclear(PGresult *res);
*/
import "C"

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

const (
	connectionOK = 0
	commandOK    = 1
	tuplesOK     = 2
	sqlStateCode = 'C'
)

// Error is a server error with its SQLSTATE code.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return fmt.Sprintf("postgres %s: %s", e.Code, e.Message) }

// ErrNUL rejects text that C strings and PostgreSQL cannot hold.
var ErrNUL = errors.New("text contains a NUL byte")

func init() { sql.Register("libpq", drv{}) }

type drv struct{}

func (drv) Open(dsn string) (driver.Conn, error) {
	cs := C.CString(dsn)
	defer C.free(unsafe.Pointer(cs))
	c := &conn{pg: C.PQconnectdb(cs)}
	if C.PQstatus(c.pg) != connectionOK {
		err := errors.New(strings.TrimSpace(C.GoString(C.PQerrorMessage(c.pg))))
		c.Close()
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	const session = "SET client_encoding = 'UTF8'; SET timezone = 'UTC'; SET datestyle = 'ISO'; SET statement_timeout = '15s'; SET client_min_messages = 'warning'"
	if _, err := c.ExecContext(context.Background(), session, nil); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// database/sql never uses one conn from two goroutines at once.
type conn struct{ pg *C.PGconn }

func (c *conn) Close() error {
	if c.pg != nil {
		C.PQfinish(c.pg)
		c.pg = nil
	}
	return nil
}

func (c *conn) IsValid() bool { return c.pg != nil && C.PQstatus(c.pg) == connectionOK }

func (c *conn) Prepare(q string) (driver.Stmt, error) { return &stmt{c, q}, nil }

func (c *conn) Begin() (driver.Tx, error) {
	if _, err := c.ExecContext(context.Background(), "BEGIN", nil); err != nil {
		return nil, err
	}
	return tx{c}, nil
}

type tx struct{ c *conn }

func (t tx) Commit() error {
	_, err := t.c.ExecContext(context.Background(), "COMMIT", nil)
	return err
}

func (t tx) Rollback() error {
	_, err := t.c.ExecContext(context.Background(), "ROLLBACK", nil)
	return err
}

// run executes a query. The caller must PQclear the result.
func (c *conn) run(ctx context.Context, q string, args []driver.NamedValue) (*C.PGresult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.ContainsRune(q, 0) {
		return nil, ErrNUL
	}
	cq := C.CString(q)
	defer C.free(unsafe.Pointer(cq))

	var res *C.PGresult
	if len(args) == 0 {
		res = C.PQexec(c.pg, cq) // allows several statements, used by migrations
	} else {
		// The array lives in C memory so it may hold C pointers.
		mem := C.calloc(C.size_t(len(args)), C.size_t(unsafe.Sizeof(uintptr(0))))
		defer C.free(mem)
		values := unsafe.Slice((**C.char)(mem), len(args))
		defer func() {
			for _, v := range values {
				C.free(unsafe.Pointer(v))
			}
		}()
		for i, a := range args {
			s, null, err := encode(a.Value)
			if err != nil {
				return nil, err
			}
			if !null {
				values[i] = C.CString(s)
			}
		}
		res = C.PQexecParams(c.pg, cq, C.int(len(args)), nil, (**C.char)(mem), nil, nil, 0)
	}
	if res == nil {
		return nil, driver.ErrBadConn
	}
	if st := C.PQresultStatus(res); st != commandOK && st != tuplesOK {
		defer C.PQclear(res)
		e := &Error{Message: strings.TrimSpace(C.GoString(C.PQresultErrorMessage(res)))}
		if code := C.PQresultErrorField(res, sqlStateCode); code != nil {
			e.Code = C.GoString(code)
		}
		return nil, e
	}
	return res, nil
}

func encode(v driver.Value) (s string, null bool, err error) {
	switch x := v.(type) {
	case nil:
		return "", true, nil
	case int64:
		return strconv.FormatInt(x, 10), false, nil
	case bool:
		return strconv.FormatBool(x), false, nil
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), false, nil
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano), false, nil
	case string:
		if strings.ContainsRune(x, 0) {
			return "", false, ErrNUL
		}
		return x, false, nil
	}
	return "", false, fmt.Errorf("unsupported parameter type %T", v)
}

func (c *conn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	res, err := c.run(ctx, q, args)
	if err != nil {
		return nil, err
	}
	defer C.PQclear(res)
	n, _ := strconv.ParseInt(C.GoString(C.PQcmdTuples(res)), 10, 64) // empty for DDL
	return driver.RowsAffected(n), nil
}

// QueryContext copies the whole result into Go memory.
func (c *conn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	res, err := c.run(ctx, q, args)
	if err != nil {
		return nil, err
	}
	defer C.PQclear(res)
	out := &rows{}
	nf := int(C.PQnfields(res))
	for j := range nf {
		out.cols = append(out.cols, C.GoString(C.PQfname(res, C.int(j))))
	}
	for i := range int(C.PQntuples(res)) {
		row := make([]driver.Value, nf)
		for j := range nf {
			ci, cj := C.int(i), C.int(j)
			if C.PQgetisnull(res, ci, cj) == 1 {
				continue
			}
			v, err := decode(uint32(C.PQftype(res, cj)), C.GoString(C.PQgetvalue(res, ci, cj)))
			if err != nil {
				return nil, err
			}
			row[j] = v
		}
		out.data = append(out.data, row)
	}
	return out, nil
}

func decode(oid uint32, s string) (driver.Value, error) {
	switch oid {
	case 16: // bool
		return s == "t", nil
	case 20, 21, 23: // int8, int2, int4
		return strconv.ParseInt(s, 10, 64)
	case 700, 701: // float4, float8
		return strconv.ParseFloat(s, 64)
	case 1184: // timestamptz, in UTC because of the session settings
		return time.Parse("2006-01-02 15:04:05.999999-07", s)
	}
	return s, nil
}

type rows struct {
	cols []string
	data [][]driver.Value
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if len(r.data) == 0 {
		return io.EOF
	}
	copy(dest, r.data[0])
	r.data = r.data[1:]
	return nil
}

type stmt struct {
	c *conn
	q string
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }
func named(args []driver.Value) []driver.NamedValue {
	out := make([]driver.NamedValue, len(args))
	for i, a := range args {
		out[i] = driver.NamedValue{Ordinal: i + 1, Value: a}
	}
	return out
}
func (s *stmt) Exec(a []driver.Value) (driver.Result, error) {
	return s.c.ExecContext(context.Background(), s.q, named(a))
}
func (s *stmt) Query(a []driver.Value) (driver.Rows, error) {
	return s.c.QueryContext(context.Background(), s.q, named(a))
}

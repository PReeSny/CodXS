package appserver

import (
	"context"
	"github.com/PReeSny/codxs/internal/codex"
	"strings"
	"testing"
)

func TestQueryDiagnostics(t *testing.T) {
	for _, c := range []struct {
		err  error
		want codex.Problem
	}{
		{&RPCError{Code: 401, Message: "token has expired PRIVATE_MARKER"}, codex.Expired},
		{&RPCError{Code: 401, Message: "PRIVATE_MARKER"}, codex.Authentication},
		{&RPCError{Code: 503, Message: "PRIVATE_MARKER"}, codex.Communication},
		{context.DeadlineExceeded, codex.Communication},
		{codex.Invalid, codex.Invalid}, {codex.Missing, codex.Missing}, {codex.Incompatible, codex.Incompatible},
	} {
		got := QueryProblem(c.err)
		if got != c.want || got.Error() == "" || strings.Contains(got.Error(), "PRIVATE_MARKER") {
			t.Fatal(got)
		}
	}
}

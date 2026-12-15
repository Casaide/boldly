package caller

import (
	"context"
	"testing"
)

// A linked account wins over a configured one; a context with no caller is the owner.
func TestCaller(t *testing.T) {
	c := Caller{ID: "ana", Accounts: map[string]string{"films": "u1", "notes": "n1"}, Linked: map[string]Link{"films": {ID: "u9", Token: "t9"}}}
	ctx := With(context.Background(), c)
	if Account(ctx, "films") != "u9" || Account(ctx, "notes") != "n1" || Token(ctx, "films") != "t9" || Token(ctx, "notes") != "" {
		t.Fatalf("accounts: %q %q", Account(ctx, "films"), Account(ctx, "notes"))
	}
	if ID(ctx) != "ana" || ID(context.Background()) != DefaultID {
		t.Fatal("ids")
	}
}

package runner

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestSharedOutputBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	budget := &outputBudget{limit: 10, cancel: cancel}
	var out, errOut string
	stdout := &streamWriter{budget: budget, stream: &out}
	stderr := &streamWriter{budget: budget, stream: &errOut}
	stdout.Write([]byte("12345678"))
	stderr.Write([]byte("abcdefgh"))
	if out != "12345678" || errOut != "ab" || !budget.exceeded() || ctx.Err() != context.Canceled {
		t.Fatalf("out=%q err=%q exceeded=%v cancelled=%v", out, errOut, budget.exceeded(), ctx.Err())
	}
}
func TestDiagnosticLimit(t *testing.T) {
	b := &limitedBuffer{limit: 4}
	n, err := b.Write([]byte(strings.Repeat("x", 100)))
	if err != nil || n != 100 || !b.overflow || b.String() != "xxxx" {
		t.Fatalf("n=%d err=%v overflow=%v output=%q", n, err, b.overflow, b.String())
	}
	if !bytes.Equal(b.Bytes(), []byte("xxxx")) {
		t.Fatal("wrong bounded bytes")
	}
}

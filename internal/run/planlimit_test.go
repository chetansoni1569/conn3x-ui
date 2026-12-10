// Copyright (c) The Conn3x Authors
// SPDX-License-Identifier: MPL-2.0

package run

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	conn3xexec "github.com/conn3xorg/conn3x-exec"

	"github.com/conn3xorg/conn3x-ui/internal/store"
)

func TestValidatePlanLimit(t *testing.T) {
	for input, want := range map[string]string{
		"":                        "",
		" web3 ":                  "web3",
		"web*":                    "web*",
		"web*:!web3":              "web*:!web3",
		"web,!web3":               "web,!web3",
		"~^web[0-9]+$":            "~^web[0-9]+$",
		"webservers[1:3]":         "webservers[1:3]",
		"!web3":                   "!web3",
		"web1 -destroy":           "web1 -destroy",
		strings.Repeat("x", 1024): strings.Repeat("x", 1024),
		strings.Repeat("é", 1024): strings.Repeat("é", 1024),
	} {
		got, err := ValidatePlanLimit(input)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", input, got, err, want)
		}
	}

	for _, input := range []string{
		"web[",
		"web1,!",
		"~(",
		"=",
		"-web3",
		"web\n3",
		"web\u202e1",
		"web\u200b1",
		"\xff",
		"web\xff",
		" \xff ",
		strings.Repeat("x", 1025),
		strings.Repeat("é", 1025),
	} {
		if got, err := ValidatePlanLimit(input); err == nil || got != "" {
			t.Errorf("%q: got %q, %v; want validation error", input, got, err)
		}
	}
}

func TestLimitUnmatchedMessages(t *testing.T) {
	limit := []string{"-limit=web33"}
	noop := func(conn3xexec.Event) error { return nil }

	for _, fromEvent := range []bool{false, true} {
		u := limitUnmatched{fromEvent: fromEvent}
		watch := u.watch(noop)
		if err := watch(conn3xexec.Event{Diagnostic: &conn3xexec.Diagnostic{Summary: "-limit matched no host"}}); err != nil {
			t.Fatal(err)
		}
		err := u.noneErr(limit)
		if fromEvent {
			if !errors.Is(err, ErrNoHost) {
				t.Errorf("event noneErr = %v, want ErrNoHost", err)
			}
			if !strings.Contains(err.Error(), "so nothing was checked") {
				t.Errorf("event noneErr = %q, want 'so nothing was checked'", err)
			}
		} else {
			if !errors.Is(err, ErrPlanNoHost) {
				t.Errorf("plan noneErr = %v, want ErrPlanNoHost", err)
			}
			if !strings.Contains(err.Error(), "so nothing was planned") {
				t.Errorf("plan noneErr = %q, want 'so nothing was planned'", err)
			}
			if strings.Contains(strings.ToLower(err.Error()), "alert") {
				t.Errorf("plan noneErr %q mentions alert", err)
			}
		}

		p := limitUnmatched{fromEvent: fromEvent}
		watch = p.watch(noop)
		if err := watch(conn3xexec.Event{Diagnostic: &conn3xexec.Diagnostic{Summary: "-limit term =ghost matched no host"}}); err != nil {
			t.Fatal(err)
		}
		msg := p.partial([]string{"-limit=web1,=ghost"})
		if fromEvent {
			if !strings.Contains(msg, "the alert names hosts this project doesn't have: ghost") {
				t.Errorf("event partial = %q", msg)
			}
		} else {
			if !strings.Contains(msg, "the host limit names hosts this project doesn't have: ghost") || strings.Contains(strings.ToLower(msg), "alert") {
				t.Errorf("plan partial = %q", msg)
			}
		}
	}
}

func TestConn3xCommandLine(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{
			args: []string{"plan", "-input=false", "-out=plan.bin"},
			want: "conn3x plan -input=false -out=plan.bin",
		},
		{
			args: []string{"plan", "-input=false", "-out=plan.bin", "-limit=web1 -destroy"},
			want: `conn3x plan -input=false -out=plan.bin -limit="web1 -destroy"`,
		},
		{
			args: []string{"plan", "-refresh-only", "-detailed-exitcode", "-input=false", "-out=plan.bin", "-limit==web1,=web2"},
			want: `conn3x plan -refresh-only -detailed-exitcode -input=false -out=plan.bin -limit="=web1,=web2"`,
		},
		{
			args: []string{"plan", "-input=false", "-out=plan.bin", `-limit=web"1`},
			want: `conn3x plan -input=false -out=plan.bin -limit="web\"1"`,
		},
	} {
		if got := conn3xCommandLine(tc.args); got != tc.want {
			t.Errorf("conn3xCommandLine(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestStartPlanRejectsInvalidUTF8(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ui.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	userID, err := st.CreateUser(ctx, "alice", "password123")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := st.CreateProject(ctx, store.Project{Name: "web", GitURL: "https://example.com/repo.git", GitRef: "main"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.Project(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(ctx, st, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Wait()

	if id, err := r.StartPlan(ctx, p, userID, nil, "\xff"); err == nil || id != 0 {
		t.Fatalf("StartPlan accepted invalid UTF-8: id=%d, err=%v", id, err)
	}
	runs, err := st.Runs(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("StartPlan inserted %d runs despite invalid UTF-8: %+v", len(runs), runs)
	}
}

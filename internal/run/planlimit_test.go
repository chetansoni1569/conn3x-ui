// Copyright (c) The Conn3x Authors
// SPDX-License-Identifier: MPL-2.0

package run

import (
	"errors"
	"strings"
	"testing"

	conn3xexec "github.com/conn3xorg/conn3x-exec"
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
		} else {
			if !errors.Is(err, ErrPlanNoHost) {
				t.Errorf("plan noneErr = %v, want ErrPlanNoHost", err)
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

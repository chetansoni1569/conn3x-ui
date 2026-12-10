// Copyright (c) The Conn3x Authors
// SPDX-License-Identifier: MPL-2.0

package run

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxPlanLimit is the longest host pattern a browser-started plan may take.
const MaxPlanLimit = 1024

var planLimitSubscript = regexp.MustCompile(`^([^\[\]*?]+)\[(-?[0-9]+)?(:)?(-?[0-9]+)?\]$`)

// ValidatePlanLimit trims and validates a Conn3x host pattern.
func ValidatePlanLimit(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("host limit must be valid UTF-8")
	}
	value := strings.TrimSpace(raw)
	if len([]rune(value)) > MaxPlanLimit {
		return "", fmt.Errorf("host limit is longer than %d characters", MaxPlanLimit)
	}
	if strings.ContainsFunc(value, unicode.IsControl) {
		return "", fmt.Errorf("host limit can't contain control characters")
	}
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", fmt.Errorf("host limit can't contain non-printable characters")
	}
	if strings.HasPrefix(value, "-") {
		return "", fmt.Errorf("host limit can't start with -")
	}
	if value == "" {
		return "", nil
	}

	var any, constrained bool
	for _, term := range splitPlanLimit(value) {
		term = strings.TrimSpace(term)
		modifier := byte(0)
		switch {
		case strings.HasPrefix(term, "&"), strings.HasPrefix(term, "!"):
			modifier = term[0]
			term = term[1:]
		}
		if term == "" {
			return "", fmt.Errorf("host limit %q has an empty term", value)
		}
		switch {
		case strings.HasPrefix(term, "="):
			if strings.TrimSpace(strings.TrimPrefix(term, "=")) == "" {
				return "", fmt.Errorf("host limit %q has an empty exact host", value)
			}
		case strings.HasPrefix(term, "~"):
			if _, err := regexp.Compile(strings.TrimPrefix(term, "~")); err != nil {
				return "", fmt.Errorf("host limit %q has an invalid regular expression: %w", value, err)
			}
		default:
			glob := term
			if glob == "all" {
				glob = "*"
			}
			if _, err := path.Match(glob, ""); err != nil && !validPlanLimitSubscript(glob) {
				return "", fmt.Errorf("host limit %q has an invalid glob %q: %w", value, term, err)
			}
		}
		if modifier == '&' || modifier == '!' {
			constrained = true
		} else {
			any = true
		}
	}
	if !any && !constrained {
		return "", fmt.Errorf("host limit %q names no hosts", value)
	}
	return value, nil
}

func validPlanLimitSubscript(pattern string) bool {
	m := planLimitSubscript.FindStringSubmatch(pattern)
	return m != nil && (m[2] != "" || m[3] != "") && (m[3] != "" || m[4] == "")
}

func splitPlanLimit(raw string) []string {
	var terms []string
	depth, start := 0, 0
	for i, r := range raw {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth = max(depth-1, 0)
		case ',', ':':
			if depth == 0 {
				if i > start {
					terms = append(terms, raw[start:i])
				}
				start = i + 1
			}
		}
	}
	if start < len(raw) {
		terms = append(terms, raw[start:])
	}
	return terms
}

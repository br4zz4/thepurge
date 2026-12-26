// Package cron parses 5-field cron expressions and the @hourly/@daily/@weekly/
// @monthly/@yearly aliases, and tells whether a scheduled time fell in a window.
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var aliases = map[string]string{
	"@hourly":   "0 * * * *",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@weekly":   "0 0 * * 0",
	"@monthly":  "0 0 1 * *",
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
}

// Schedule is a parsed cron expression: minute hour day-of-month month day-of-week.
type Schedule struct {
	min, hour, dom, mon, dow uint64
	domAny, dowAny           bool
}

type bounds struct{ lo, hi int }

var fieldBounds = []bounds{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}

// Parse accepts "m h dom mon dow" (with *, lists, ranges and /step) or an alias.
func Parse(spec string) (Schedule, error) {
	spec = strings.TrimSpace(spec)
	if a, ok := aliases[strings.ToLower(spec)]; ok {
		spec = a
	}
	f := strings.Fields(spec)
	if len(f) != 5 {
		return Schedule{}, fmt.Errorf("cron %q: want 5 fields or an alias (@hourly, @daily, @weekly, @monthly, @yearly)", spec)
	}
	var masks [5]uint64
	for i, field := range f {
		m, err := parseField(field, fieldBounds[i])
		if err != nil {
			return Schedule{}, fmt.Errorf("cron %q: %w", spec, err)
		}
		masks[i] = m
	}
	if masks[4]&(1<<7) != 0 {
		masks[4] |= 1
	}
	masks[4] &^= 1 << 7
	return Schedule{
		min: masks[0], hour: masks[1], dom: masks[2], mon: masks[3], dow: masks[4],
		domAny: f[2] == "*", dowAny: f[4] == "*",
	}, nil
}

func parseField(field string, b bounds) (uint64, error) {
	var mask uint64
	for _, part := range strings.Split(field, ",") {
		rng, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return 0, fmt.Errorf("bad step %q", stepStr)
			}
			step = n
		}
		lo, hi := b.lo, b.hi
		if rng != "*" {
			a, z, isRange := strings.Cut(rng, "-")
			l, err := strconv.Atoi(a)
			if err != nil {
				return 0, fmt.Errorf("bad value %q", a)
			}
			lo, hi = l, l
			if isRange {
				h, err := strconv.Atoi(z)
				if err != nil {
					return 0, fmt.Errorf("bad value %q", z)
				}
				hi = h
			} else if hasStep {
				hi = b.hi
			}
		}
		if lo < b.lo || hi > b.hi || lo > hi {
			return 0, fmt.Errorf("value out of range %d-%d in %q", b.lo, b.hi, part)
		}
		for v := lo; v <= hi; v += step {
			mask |= 1 << uint(v)
		}
	}
	return mask, nil
}

func (s Schedule) matches(t time.Time) bool {
	if s.min&(1<<uint(t.Minute())) == 0 || s.hour&(1<<uint(t.Hour())) == 0 || s.mon&(1<<uint(t.Month())) == 0 {
		return false
	}
	domOK := s.dom&(1<<uint(t.Day())) != 0
	dowOK := s.dow&(1<<uint(t.Weekday())) != 0
	if s.domAny || s.dowAny {
		return domOK && dowOK
	}
	return domOK || dowOK
}

// Due reports whether a scheduled time t exists with last < t <= now. A zero
// last means the schedule never ran, which is always due.
func (s Schedule) Due(last, now time.Time) bool {
	if last.IsZero() {
		return true
	}
	t := last.Truncate(time.Minute).Add(time.Minute)
	for limit := 0; !t.After(now) && limit < 600000; limit++ {
		if s.matches(t) {
			return true
		}
		t = t.Add(time.Minute)
	}
	return false
}

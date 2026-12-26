package cron

import (
	"testing"
	"time"
)

func at(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

func mustParse(t *testing.T, spec string) Schedule {
	t.Helper()
	s, err := Parse(spec)
	if err != nil {
		t.Fatalf("Parse(%q) = %v", spec, err)
	}
	return s
}

func TestParseAcceptsValidSpecs(t *testing.T) {
	specs := []string{
		"@hourly", "@daily", "@midnight", "@weekly", "@monthly", "@yearly", "@annually", "@DAILY",
		"* * * * *", "0 0 * * *", "5 4 * * 0", "0 0 1 1 *", "0 0 * * 7",
		"1,2,3 * * * *", "10-20 * * * *", "*/15 * * * *", "0-30/10 * * * *", "5/20 * * * *",
		"0 9-17 * * 1-5", "0 0 1,15 * *", "  0   0 * * *  ",
	}
	for _, s := range specs {
		t.Run(s, func(t *testing.T) {
			// act
			_, err := Parse(s)

			// assert
			if err != nil {
				t.Errorf("Parse(%q) = %v, want nil", s, err)
			}
		})
	}
}

func TestParseRejectsInvalidSpecs(t *testing.T) {
	specs := []string{
		"", "@sometimes", "* * * *", "* * * * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * 32 * *",
		"* * * 0 *", "* * * 13 *", "* * * * 8", "-1 * * * *", "a * * * *", "1- * * * *", "*/0 * * * *",
		"*/x * * * *", "30-10 * * * *", "1,,2 * * * *", "1-2-3 * * * *",
	}
	for _, s := range specs {
		t.Run(s, func(t *testing.T) {
			// act
			_, err := Parse(s)

			// assert
			if err == nil {
				t.Errorf("Parse(%q) = nil, want error", s)
			}
		})
	}
}

func TestDue(t *testing.T) {
	cases := []struct {
		name string
		spec string
		last time.Time
		now  time.Time
		want bool
	}{
		{"last zero is always due", "0 3 * * *", time.Time{}, at(2026, 1, 10, 0, 0), true},
		{"before the scheduled time", "30 3 * * *", at(2026, 1, 10, 0, 0), at(2026, 1, 10, 3, 29), false},
		{"exactly at the scheduled time", "30 3 * * *", at(2026, 1, 10, 0, 0), at(2026, 1, 10, 3, 30), true},
		{"after the scheduled time", "30 3 * * *", at(2026, 1, 10, 0, 0), at(2026, 1, 10, 9, 0), true},
		{"last exactly at scheduled time is excluded", "30 3 * * *", at(2026, 1, 10, 3, 30), at(2026, 1, 10, 9, 0), false},
		{"already ran after today's slot", "30 3 * * *", at(2026, 1, 10, 4, 0), at(2026, 1, 10, 23, 0), false},
		{"next day slot reached", "30 3 * * *", at(2026, 1, 10, 4, 0), at(2026, 1, 11, 3, 30), true},
		{"window crossing midnight", "0 0 * * *", at(2026, 1, 10, 23, 0), at(2026, 1, 11, 0, 30), true},
		{"window crossing midnight, slot at 1am missed", "0 1 * * *", at(2026, 1, 10, 23, 0), at(2026, 1, 11, 0, 30), false},
		{"window crossing midnight, slot at 1am reached", "0 1 * * *", at(2026, 1, 10, 23, 0), at(2026, 1, 11, 1, 0), true},
		{"hourly not yet", "@hourly", at(2026, 1, 10, 12, 10), at(2026, 1, 10, 12, 59), false},
		{"hourly next hour", "@hourly", at(2026, 1, 10, 12, 10), at(2026, 1, 10, 13, 0), true},
		{"hourly with seconds in last", "@hourly", time.Date(2026, 1, 10, 12, 0, 30, 0, time.UTC), at(2026, 1, 10, 12, 59), false},
		{"daily crosses midnight", "@daily", at(2026, 1, 10, 12, 0), at(2026, 1, 11, 0, 0), true},
		{"daily within day", "@daily", at(2026, 1, 10, 0, 1), at(2026, 1, 10, 23, 59), false},
		{"monthly before the 1st", "@monthly", at(2026, 1, 1, 0, 0), at(2026, 1, 31, 23, 59), false},
		{"monthly on the 1st", "@monthly", at(2026, 1, 1, 0, 30), at(2026, 2, 1, 0, 0), true},
		{"weekly on sunday", "@weekly", at(2026, 1, 4, 0, 30), at(2026, 1, 11, 0, 0), true},
		{"weekly before sunday", "@weekly", at(2026, 1, 4, 0, 30), at(2026, 1, 10, 23, 59), false},
		{"step every 15 minutes", "*/15 * * * *", at(2026, 1, 10, 12, 1), at(2026, 1, 10, 12, 14), false},
		{"step every 15 minutes hit", "*/15 * * * *", at(2026, 1, 10, 12, 1), at(2026, 1, 10, 12, 15), true},
		{"range with step", "0-30/10 * * * *", at(2026, 1, 10, 12, 31), at(2026, 1, 10, 12, 59), false},
		{"list of hours", "0 6,18 * * *", at(2026, 1, 10, 7, 0), at(2026, 1, 10, 17, 59), false},
		{"list of hours hit", "0 6,18 * * *", at(2026, 1, 10, 7, 0), at(2026, 1, 10, 18, 0), true},
		{"month restriction misses", "0 0 * 3 *", at(2026, 1, 10, 0, 0), at(2026, 2, 28, 23, 59), false},
		{"month restriction hits", "0 0 * 3 *", at(2026, 1, 10, 0, 0), at(2026, 3, 1, 0, 0), true},
		{"dow only (2026-01-10 is Saturday): monday missed", "0 0 * * 1", at(2026, 1, 10, 1, 0), at(2026, 1, 11, 23, 59), false},
		{"dow only: monday hit", "0 0 * * 1", at(2026, 1, 10, 1, 0), at(2026, 1, 12, 0, 0), true},
		{"dow 7 is sunday", "0 0 * * 7", at(2026, 1, 10, 1, 0), at(2026, 1, 11, 0, 0), true},
		{"dow 7 is not monday", "0 0 * * 7", at(2026, 1, 11, 1, 0), at(2026, 1, 12, 23, 59), false},
		{"dow 0 and 7 agree", "0 0 * * 0", at(2026, 1, 10, 1, 0), at(2026, 1, 11, 0, 0), true},
		{"dom and dow both restricted: OR via dom", "0 0 15 * 1", at(2026, 1, 13, 0, 0), at(2026, 1, 15, 0, 0), true},
		{"dom and dow both restricted: OR via dow", "0 0 15 * 1", at(2026, 1, 10, 1, 0), at(2026, 1, 12, 0, 0), true},
		{"dom and dow both restricted: neither", "0 0 15 * 1", at(2026, 1, 12, 1, 0), at(2026, 1, 14, 23, 59), false},
		{"dom restricted, dow any: AND", "0 0 15 * *", at(2026, 1, 10, 1, 0), at(2026, 1, 14, 23, 59), false},
		{"dom any, dow restricted: AND", "0 0 * * 1", at(2026, 1, 12, 1, 0), at(2026, 1, 18, 23, 59), false},
		{"yearly after more than a year", "@yearly", at(2024, 1, 1, 0, 30), at(2026, 1, 10, 12, 0), true},
		{"last in the future is not due", "@hourly", at(2026, 1, 11, 0, 0), at(2026, 1, 10, 12, 0), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// arrange
			s := mustParse(t, c.spec)

			// act
			got := s.Due(c.last, c.now)

			// assert
			if got != c.want {
				t.Errorf("Due(%v, %v) for %q = %v, want %v", c.last, c.now, c.spec, got, c.want)
			}
		})
	}
}

func TestAliasesMatchTheirExpansions(t *testing.T) {
	pairs := map[string]string{
		"@hourly": "0 * * * *", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@weekly": "0 0 * * 0",
		"@monthly": "0 0 1 * *", "@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *",
	}
	last, now := at(2026, 1, 1, 0, 30), at(2026, 1, 20, 12, 0)
	for alias, full := range pairs {
		t.Run(alias, func(t *testing.T) {
			// arrange
			a, b := mustParse(t, alias), mustParse(t, full)

			// act
			ga, gb := a.Due(last, now), b.Due(last, now)

			// assert
			if ga != gb {
				t.Errorf("%s Due=%v but %q Due=%v", alias, ga, full, gb)
			}
		})
	}
}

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

func TestDueFindsSlotMoreThanOneYearAfterLast(t *testing.T) {
	// arrange
	s := mustParse(t, "0 0 29 2 *")

	// act
	got := s.Due(at(2026, 1, 1, 0, 0), at(2028, 3, 1, 0, 0))

	// assert
	if !got {
		t.Error("Due = false, want true: 2028-02-29 00:00 falls inside the window")
	}
}

func TestDueLeapDayWithFourYearWindow(t *testing.T) {
	// arrange
	s := mustParse(t, "0 0 29 2 *")

	// act
	hit := s.Due(at(2024, 3, 1, 0, 0), at(2028, 3, 1, 0, 0))
	miss := s.Due(at(2024, 3, 1, 0, 0), at(2028, 2, 28, 23, 59))

	// assert
	if !hit {
		t.Error("window up to 2028-03-01 must contain 2028-02-29")
	}
	if miss {
		t.Error("window ending 2028-02-28 must not contain a 29 Feb slot")
	}
}

func TestDueNeverMatchingScheduleReturnsFalseQuickly(t *testing.T) {
	// arrange
	s := mustParse(t, "0 0 31 2 *")
	done := make(chan bool, 1)

	// act
	go func() { done <- s.Due(at(2000, 1, 1, 0, 0), at(2100, 1, 1, 0, 0)) }()

	// assert
	select {
	case got := <-done:
		if got {
			t.Error("Due = true, want false for a schedule that never matches")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Due did not return in 5s")
	}
}

func TestDueYearlyWithTenYearWindow(t *testing.T) {
	// arrange
	s := mustParse(t, "@yearly")

	// act
	long := s.Due(at(2016, 1, 1, 0, 0), at(2026, 1, 10, 0, 0))
	short := s.Due(at(2026, 1, 1, 0, 0), at(2026, 12, 31, 23, 59))

	// assert
	if !long {
		t.Error("ten-year window must be due")
	}
	if short {
		t.Error("window after this year's slot and before the next must not be due")
	}
}

func TestDueUsesTheLocationOfTheTimes(t *testing.T) {
	// arrange
	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	s := mustParse(t, "0 0 * * *")
	last := time.Date(2026, 1, 10, 22, 0, 0, 0, sp)

	// act
	before := s.Due(last, time.Date(2026, 1, 10, 23, 59, 0, 0, sp))
	at0 := s.Due(last, time.Date(2026, 1, 11, 0, 0, 0, 0, sp))
	utcMidnightOnly := s.Due(last, time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC))

	// assert
	if before {
		t.Error("23:59 local must not be due")
	}
	if !at0 {
		t.Error("00:00 local must be due")
	}
	if utcMidnightOnly {
		t.Error("00:00 UTC is 21:00 local on the 10th, which is before the local midnight slot")
	}
}

func TestDueAcrossDaylightSavingFallBackDoesNotLoopOrSkipDays(t *testing.T) {
	// arrange
	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	s := mustParse(t, "30 12 * * *")
	last := time.Date(2019, 2, 16, 13, 0, 0, 0, sp)

	// act
	before := s.Due(last, time.Date(2019, 2, 17, 12, 29, 0, 0, sp))
	after := s.Due(last, time.Date(2019, 2, 17, 12, 30, 0, 0, sp))

	// assert
	if before {
		t.Error("must not be due before 12:30 on the fall-back day")
	}
	if !after {
		t.Error("must be due at 12:30 on the fall-back day")
	}
}

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	return loc
}

func TestDueAcrossDaylightSavingSpringForward(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	last := time.Date(2018, 11, 3, 23, 30, 0, 0, sp)
	hourly := mustParse(t, "@hourly")
	oneAM := mustParse(t, "0 1 * * *")
	tenPM := mustParse(t, "0 22 * * *")

	// act
	gotHourly := hourly.Due(last, time.Date(2018, 11, 4, 1, 0, 0, 0, sp))
	gotOneAM := oneAM.Due(last, time.Date(2018, 11, 4, 1, 0, 0, 0, sp))
	gotTenPM := tenPM.Due(last, time.Date(2018, 11, 4, 21, 59, 0, 0, sp))
	gotTenPMLater := tenPM.Due(last, time.Date(2018, 11, 4, 22, 0, 0, 0, sp))

	// assert
	if !gotHourly {
		t.Error("hourly must be due once 01:00 (first local hour after the gap) is reached")
	}
	if !gotOneAM {
		t.Error("01:00 slot must be due on the DST gap day")
	}
	if gotTenPM {
		t.Error("22:00 slot must not be due at 21:59")
	}
	if !gotTenPMLater {
		t.Error("22:00 slot must be due at 22:00")
	}
}

func TestDueAcrossSpringForwardGapInNewYork(t *testing.T) {
	// arrange
	ny := loadZone(t, "America/New_York")
	s := mustParse(t, "0 12 * * *")
	last := time.Date(2026, 3, 8, 0, 30, 0, 0, ny)

	// act
	before := s.Due(last, time.Date(2026, 3, 8, 11, 59, 0, 0, ny))
	after := s.Due(last, time.Date(2026, 3, 8, 12, 0, 0, 0, ny))

	// assert
	if before {
		t.Error("must not be due before 12:00 on the gap day")
	}
	if !after {
		t.Error("must be due at 12:00 on the gap day")
	}
}

func TestDueMidnightSchedulesAroundMidnightGapInSaoPaulo(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	for _, spec := range []string{"@daily", "0 0 * * *"} {
		t.Run(spec, func(t *testing.T) {
			// arrange
			s := mustParse(t, spec)

			// act
			nextDay := s.Due(time.Date(2018, 11, 4, 12, 0, 0, 0, sp), time.Date(2018, 11, 5, 0, 0, 0, 0, sp))
			sameDay := s.Due(time.Date(2018, 11, 5, 0, 0, 0, 0, sp), time.Date(2018, 11, 5, 23, 59, 0, 0, sp))

			// assert
			if !nextDay {
				t.Error("midnight of 2018-11-05 must be due")
			}
			if sameDay {
				t.Error("no slot between 2018-11-05 00:00 (excluded) and 23:59")
			}
		})
	}
}

func TestDueGapHourScheduleInNewYork(t *testing.T) {
	// arrange
	ny := loadZone(t, "America/New_York")
	s := mustParse(t, "30 2 * * *")
	last := time.Date(2026, 3, 7, 12, 0, 0, 0, ny)

	// act
	onDayBefore := s.Due(last, time.Date(2026, 3, 8, 1, 59, 0, 0, ny))
	nextDay := s.Due(last, time.Date(2026, 3, 9, 2, 30, 0, 0, ny))
	afterGapDay := s.Due(time.Date(2026, 3, 8, 12, 0, 0, 0, ny), time.Date(2026, 3, 9, 2, 29, 0, 0, ny))

	// assert
	if onDayBefore {
		t.Error("no slot before the gap on 2026-03-08")
	}
	if !nextDay {
		t.Error("slot of 2026-03-09 02:30 must be due")
	}
	if afterGapDay {
		t.Error("window 03-08 12:00..03-09 02:29 has no 02:30 slot")
	}
}

func TestDueDaylightSavingSearchIsFast(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	ny := loadZone(t, "America/New_York")
	start := time.Now()

	// act
	mustParse(t, "@daily").Due(time.Date(2018, 11, 3, 12, 0, 0, 0, sp), time.Date(2018, 11, 4, 12, 0, 0, 0, sp))
	mustParse(t, "30 2 * * *").Due(time.Date(2026, 3, 7, 12, 0, 0, 0, ny), time.Date(2026, 3, 9, 2, 29, 0, 0, ny))
	mustParse(t, "0 0 31 2 *").Due(time.Date(2000, 1, 1, 0, 0, 0, 0, ny), time.Date(2100, 1, 1, 0, 0, 0, 0, ny))
	elapsed := time.Since(start)

	// assert
	if elapsed > 2*time.Second {
		t.Errorf("DST searches took %v, want < 2s", elapsed)
	}
}

func TestDueMidnightSlotInsideGapIsNotSkipped(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	for _, spec := range []string{"@daily", "0 0 * * *"} {
		t.Run(spec, func(t *testing.T) {
			// arrange
			s := mustParse(t, spec)
			last := time.Date(2018, 11, 3, 12, 0, 0, 0, sp)

			// act
			beforeJump := s.Due(last, time.Date(2018, 11, 3, 23, 59, 0, 0, sp))
			firstPass := s.Due(last, time.Date(2018, 11, 4, 1, 0, 0, 0, sp))
			wholeDay := s.Due(last, time.Date(2018, 11, 4, 12, 0, 0, 0, sp))
			afterFiring := s.Due(time.Date(2018, 11, 4, 1, 0, 0, 0, sp), time.Date(2018, 11, 4, 23, 59, 0, 0, sp))

			// assert
			if beforeJump {
				t.Error("must not be due before the jump")
			}
			if !firstPass {
				t.Error("slot inside the gap must fire on the first pass after the jump")
			}
			if !wholeDay {
				t.Error("slot inside the gap must not be skipped over the whole day")
			}
			if afterFiring {
				t.Error("must not fire again once it ran after the jump")
			}
		})
	}
}

func TestDueGapSlotFiresAfterJumpInNewYork(t *testing.T) {
	// arrange
	ny := loadZone(t, "America/New_York")
	s := mustParse(t, "30 2 * * *")
	last := time.Date(2026, 3, 7, 12, 0, 0, 0, ny)

	// act
	beforeJump := s.Due(last, time.Date(2026, 3, 8, 1, 59, 0, 0, ny))
	afterJump := s.Due(last, time.Date(2026, 3, 8, 3, 0, 0, 0, ny))
	againSameDay := s.Due(time.Date(2026, 3, 8, 3, 0, 0, 0, ny), time.Date(2026, 3, 8, 23, 59, 0, 0, ny))
	nextDay := s.Due(time.Date(2026, 3, 8, 3, 0, 0, 0, ny), time.Date(2026, 3, 9, 2, 30, 0, 0, ny))

	// assert
	if beforeJump {
		t.Error("must not be due before the jump")
	}
	if !afterJump {
		t.Error("02:30 slot must fire at the first pass after the jump (03:00)")
	}
	if againSameDay {
		t.Error("must not fire twice on the gap day")
	}
	if !nextDay {
		t.Error("next day 02:30 must be due")
	}
}

func TestDueFallBackRepeatedHourDoesNotFireTwice(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	firstOccurrence := time.Date(2019, 2, 17, 1, 30, 0, 0, time.UTC).In(sp)
	secondOccurrence := time.Date(2019, 2, 17, 2, 30, 0, 0, time.UTC).In(sp)
	for _, spec := range []string{"0 23 * * *", "30 23 * * *"} {
		t.Run(spec, func(t *testing.T) {
			// arrange
			s := mustParse(t, spec)

			// act
			got := s.Due(firstOccurrence, secondOccurrence)

			// assert
			if got {
				t.Errorf("Due(%v, %v) = true, want false: the repeated hour must not fire twice", firstOccurrence, secondOccurrence)
			}
		})
	}
}

func TestDueFallBackHourFiresOnceBeforeTheRepeat(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	s := mustParse(t, "30 23 * * *")
	last := time.Date(2019, 2, 16, 12, 0, 0, 0, sp)
	firstOccurrence := time.Date(2019, 2, 17, 1, 30, 0, 0, time.UTC).In(sp)

	// act
	got := s.Due(last, firstOccurrence)

	// assert
	if !got {
		t.Error("slot at the first 23:30 must be due")
	}
}

func TestDueConvertsNowToTheZoneOfLast(t *testing.T) {
	// arrange
	sp := loadZone(t, "America/Sao_Paulo")
	s := mustParse(t, "0 0 * * *")
	last := time.Date(2026, 1, 10, 22, 0, 0, 0, sp)

	// act
	notYet := s.Due(last, time.Date(2026, 1, 11, 2, 59, 0, 0, time.UTC))
	reached := s.Due(last, time.Date(2026, 1, 11, 3, 0, 0, 0, time.UTC))

	// assert
	if notYet {
		t.Error("02:59 UTC is 23:59 local, before the local midnight")
	}
	if !reached {
		t.Error("03:00 UTC is 00:00 local, the slot is reached")
	}
}

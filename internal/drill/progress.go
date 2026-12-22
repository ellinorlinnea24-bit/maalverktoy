package drill

import (
	"fmt"
	"time"
)

// Progress is the stars, the XP, the day streak and the daily goal,
// as gehoer keeps them (the lesson records and settings left out). A day
// is YYYY-MM-DD where the reader was when they answered.
type Progress struct {
	// one for every right answer
	Stars int `json:"stars"`
	// every point ever won, for the rank
	XP int `json:"xp"`

	// days in a row with at least one right answer, and the last
	// such day, YYYY-MM-DD
	StreakDays int    `json:"streakDays"`
	StreakLast string `json:"streakLast"`
	// the streak that broke, while it may be repaired: its days and
	// its last day (RollDay, Repair)
	BrokenDays int    `json:"brokenDays,omitempty"`
	BrokenLast string `json:"brokenLast,omitempty"`
	// the day GoalDone counts for, and the right answers that day,
	// with the head start
	GoalDay  string `json:"goalDay"`
	GoalDone int    `json:"goalDone"`
}

// DailyGoal is the right answers a day asks for, as in gehoer.
const DailyGoal = 20

// HeadStart is the right answers the daily goal begins with, a gift
// for coming back (the endowed progress effect, Nunes & Drèze 2006).
const HeadStart = 3

// Now is the time the cards and the log are kept by.
var Now = time.Now

// DayOf is the date at t, by the clock t was read from.
func DayOf(t time.Time) string { return t.Format("2006-01-02") }

func dayBefore(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

// daysBetween counts the days from a to b; 0 when either cannot be
// read.
func daysBetween(a, b string) int {
	ta, errA := time.Parse("2006-01-02", a)
	tb, errB := time.Parse("2006-01-02", b)
	if errA != nil || errB != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours()/24 + 0.5)
}

// RollDay starts a new day: the goal with its head start; and when a
// day or more was missed, the streak breaks, and is kept as broken
// (BrokenDays, BrokenLast) so it can still be repaired. Days never go
// backwards: who flies west still counts for the day they left on.
func (p *Progress) RollDay(now string) {
	if now <= p.GoalDay {
		return
	}
	p.GoalDay, p.GoalDone = now, HeadStart
	last := p.StreakLast
	if last == "" || last == now || last == dayBefore(now) {
		return
	}
	if p.StreakDays > 0 {
		p.BrokenDays, p.BrokenLast = p.StreakDays, last
	}
	p.StreakDays = 0
}

// On is the progress as it looks on a later day.
func (p Progress) On(day string) Progress {
	p.RollDay(day)
	return p
}

// PlayedToday reports whether the streak has been kept today.
func (p *Progress) PlayedToday() bool { return p.StreakLast == p.GoalDay }

// CatchUpDays is the most days missed that playing can make good.
const CatchUpDays = 3

// RepairGoal is the right answers today, the head start with them,
// that repair the broken streak by catching up: goal for today and
// goal for each day missed. It is 0 when the streak cannot be
// repaired so.
func (p *Progress) RepairGoal(goal int) int {
	if p.BrokenDays == 0 {
		return 0
	}
	today := p.GoalDay
	back := p.StreakDays == 0 ||
		p.StreakDays == 1 && p.StreakLast == today
	if !back {
		return 0
	}
	missed := daysBetween(p.BrokenLast, today) - 1
	if missed < 1 || missed > CatchUpDays {
		return 0
	}
	return goal * (missed + 1)
}

// Repair makes good the broken streak: the days missed count as kept.
func (p *Progress) Repair() bool {
	if p.BrokenDays == 0 {
		return false
	}
	start := p.BrokenLast
	for i := 0; i < p.BrokenDays-1; i++ {
		start = dayBefore(start)
	}
	end := p.GoalDay
	if !p.PlayedToday() {
		end = dayBefore(end)
	}
	p.StreakDays = daysBetween(start, end) + 1
	p.StreakLast = end
	p.BrokenDays, p.BrokenLast = 0, ""
	return true
}

// CountRight counts a right answer towards the day, as gehoer's
// countRight does: a star, the streak on the first one, the goal,
// and the repair when today's catching up reaches it. It reports
// whether this answer began the day's streak.
func (p *Progress) CountRight(day string, points int) (newDay bool) {
	p.RollDay(day)
	p.Stars++
	p.XP += points
	p.GoalDone++
	if !p.PlayedToday() {
		p.StreakDays++
		p.StreakLast = p.GoalDay
		newDay = true
	}
	goal := p.RepairGoal(DailyGoal)
	if goal > 0 && p.GoalDone >= goal {
		p.Repair()
	}
	return newDay
}

func fmtInt(format string, n int) string { return fmt.Sprintf(format, n) }

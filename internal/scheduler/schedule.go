package scheduler

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// Schedule is a trigger definition. Construct one with Every or Cron; the
// zero value is invalid.
type Schedule struct {
	kind  scheduleKind
	every time.Duration
	expr  string
}

type scheduleKind uint8

const (
	scheduleInvalid scheduleKind = iota
	scheduleEvery
	scheduleCron
)

// Every returns a fixed-delay schedule: each run starts at least d after the
// previous run ends. It is not a fixed rate.
func Every(d time.Duration) Schedule {
	return Schedule{kind: scheduleEvery, every: d}
}

// Cron returns a standard five-field calendar schedule. The expression is
// interpreted in Options.Location and must not embed a timezone.
func Cron(expr string) Schedule {
	return Schedule{kind: scheduleCron, expr: expr}
}

func (s Schedule) compile(loc *time.Location) (func(time.Time) time.Time, error) {
	switch s.kind {
	case scheduleEvery:
		if s.every <= 0 {
			return nil, fmt.Errorf("interval must be positive: %s", s.every)
		}
		return func(t time.Time) time.Time { return t.Add(s.every) }, nil

	case scheduleCron:
		expr := strings.TrimSpace(s.expr)
		if expr == "" {
			return nil, errors.New("empty cron expression")
		}
		if strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=") {
			return nil, errors.New("cron expression must not contain a timezone; use Options.Location")
		}

		parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		parsed, err := parser.Parse(expr)
		if err != nil {
			return nil, fmt.Errorf("invalid cron %q: %w", expr, err)
		}

		// The parser defaults to time.Local. Passing t in loc makes it
		// calculate the schedule in loc, then convert the result back.
		return func(t time.Time) time.Time {
			return parsed.Next(t.In(loc)).In(t.Location())
		}, nil

	case scheduleInvalid:
		return nil, errors.New("schedule is not set")
	default:
		return nil, errors.New("invalid schedule")
	}
}

package cube

import (
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day written YYYY-MM-DD. Casting and testing are recorded
// to the day; test ages are whole days between the two.
type Date string

const dateLayout = "2006-01-02"

// ParseDate checks a typed day. An empty string is refused: no date is ever
// guessed for the user.
func ParseDate(raw, what string) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%s is empty", what)
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return "", fmt.Errorf("%s %q is not a date written YYYY-MM-DD", what, raw)
	}
	if t.Year() < 1990 || t.Year() > 2200 {
		return "", fmt.Errorf("%s %q is not a plausible year", what, raw)
	}
	return Date(t.Format(dateLayout)), nil
}

func (d Date) t() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

// AddDays is the day n days after d.
func (d Date) AddDays(n int) Date { return Date(d.t().AddDate(0, 0, n).Format(dateLayout)) }

// DaysTo is the number of whole days from d to later (negative if later is earlier).
func (d Date) DaysTo(later Date) int { return int(later.t().Sub(d.t()).Hours() / 24) }

// Today is the local calendar day at the moment of asking. It is read on every
// request, never cached, so a page left open overnight does not judge
// tomorrow's tests against yesterday.
func Today() Date { return Date(time.Now().Format(dateLayout)) }

func (d Date) String() string { return string(d) }

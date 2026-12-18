//go:build js && wasm

package locale_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/locale"
)

func check(t *testing.T, want string) func(string, error) {
	return func(got string, err error) {
		t.Helper()
		// The spaces before units differ between versions of browsers.
		got = strings.NewReplacer("\u202f", " ", "\u00a0", " ").Replace(got)
		if err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
}

func TestLocale(t *testing.T) {
	locale.Language = "fr-FR"
	date := time.Date(2026, 7, 14, 22, 5, 0, 0, time.UTC)
	locale.TimeZone()
	refs := core.LiveRefs()
	check(t, "15/07/2026")(locale.Date(date, locale.DateOptions{TimeZone: "Europe/Paris"}))
	check(t, "mercredi 15 juillet 2026")(locale.Date(date, locale.DateOptions{TimeZone: "Europe/Paris", DateStyle: "full"}))
	check(t, "14 Jul 2026, 22:05")(locale.Date(date, locale.DateOptions{Language: "en-GB", TimeZone: "UTC", Day: "numeric", Month: "short", Year: "numeric", Hour: "2-digit", Minute: "2-digit"}))
	two := 2
	check(t, "1 234,50 €")(locale.Number(1234.5, locale.NumberOptions{Style: "currency", Currency: "EUR"}))
	check(t, "0.33")(locale.Number(1.0/3, locale.NumberOptions{Language: "en", Fraction: &two}))
	check(t, "hier")(locale.Relative(-1, "day"))
	check(t, "dans 3 heures")(locale.Relative(3, "hour"))
	check(t, "a, b et c")(locale.List("a", "b", "c"))
	check(t, "one")(locale.Plural(1))
	if _, err := locale.Number(1, locale.NumberOptions{Style: "nope"}); err == nil {
		t.Error("expected an error")
	}
	c, err := locale.NewCollator("", true)
	if err != nil {
		t.Fatal(err)
	}
	list := []string{"zèbre", "a10", "École", "a2", "eau"}
	slices.SortFunc(list, c.Compare)
	if got := strings.Join(list, " "); got != "a2 a10 eau École zèbre" {
		t.Errorf("got %s", got)
	}
	c.Release()
	if n := core.LiveRefs(); n > refs+5 { // the constructors
		t.Errorf("refs: %d -> %d", refs, n)
	}
	if z, err := locale.TimeZone(); err != nil || z == "" {
		t.Error(z, err)
	}
}

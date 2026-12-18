//go:build js && wasm

package locale

import (
	"time"

	"github.com/realPy/hogosuru/v2/core"
)

var (
	nIntl     = core.N("Intl")
	nDateTime = core.N("DateTimeFormat")
	nNumber   = core.N("NumberFormat")
	nRelative = core.N("RelativeTimeFormat")
	nList     = core.N("ListFormat")
	nPlural   = core.N("PluralRules")
	nCollator = core.N("Collator")
	nFormat   = core.N("format")
	nSelect   = core.N("select")
	nCompare  = core.N("compare")

	nDateStyle   = core.N("dateStyle")
	nTimeStyle   = core.N("timeStyle")
	nTimeZone    = core.N("timeZone")
	nWeekday     = core.N("weekday")
	nYear        = core.N("year")
	nMonth       = core.N("month")
	nDay         = core.N("day")
	nHour        = core.N("hour")
	nMinute      = core.N("minute")
	nSecond      = core.N("second")
	nZoneName    = core.N("timeZoneName")
	nStyle       = core.N("style")
	nCurrency    = core.N("currency")
	nUnit        = core.N("unit")
	nNotation    = core.N("notation")
	nMinFraction = core.N("minimumFractionDigits")
	nMaxFraction = core.N("maximumFractionDigits")
	nNumeric     = core.N("numeric")

	nResolved = core.N("resolvedOptions")
)

// Language is the language used by default, such as "fr-FR". Empty, it is the
// one of the browser.
var Language string

// construct makes an object of Intl.
func construct(class *core.Name, lang string, options core.Fields) (core.Ref, error) {
	intl, err := core.Global.GetOwned(nIntl)
	if err != nil {
		return core.Null, err
	}
	ctor, err := intl.GetOwned(class)
	if err != nil {
		return core.Null, err
	}
	if lang == "" {
		lang = Language
	}
	var language core.Arg
	if lang != "" {
		language = core.String(lang)
	}
	return ctor.New(language, options.Arg())
}

func add(f *core.Fields, n *core.Name, v string) {
	if v != "" {
		f.Add(n, core.String(v))
	}
}

// DateOptions says what to write of a date. Either use DateStyle and TimeStyle,
// or the fields one by one. The zero value gives the date with numbers.
type DateOptions struct {
	Language string // "fr", "en-GB"...
	TimeZone string // "Europe/Paris"; by default the one of the user

	DateStyle string // "full", "long", "medium" or "short"
	TimeStyle string // the same

	Weekday      string // "long", "short" or "narrow"
	Year         string // "numeric" or "2-digit"
	Month        string // "numeric", "2-digit", "long", "short" or "narrow"
	Day          string // "numeric" or "2-digit"
	Hour         string // the same
	Minute       string // the same
	Second       string // the same
	TimeZoneName string // "short" or "long"
}

// Date writes a date. The time zone of t does not matter.
func Date(t time.Time, o DateOptions) (string, error) { return DateMilli(float64(t.UnixMilli()), o) }

// DateMilli writes a date given as in JavaScript, in milliseconds since 1970.
func DateMilli(ms float64, o DateOptions) (string, error) {
	var f core.Fields
	add(&f, nTimeZone, o.TimeZone)
	add(&f, nDateStyle, o.DateStyle)
	add(&f, nTimeStyle, o.TimeStyle)
	add(&f, nWeekday, o.Weekday)
	add(&f, nYear, o.Year)
	add(&f, nMonth, o.Month)
	add(&f, nDay, o.Day)
	add(&f, nHour, o.Hour)
	add(&f, nMinute, o.Minute)
	add(&f, nSecond, o.Second)
	add(&f, nZoneName, o.TimeZoneName)
	d, err := construct(nDateTime, o.Language, f)
	if err != nil {
		return "", err
	}
	defer d.Release()
	return d.CallString(nFormat, core.Float(ms))
}

// TimeZone returns the time zone of the user, such as "Europe/Paris".
func TimeZone() (string, error) {
	d, err := construct(nDateTime, "", nil)
	if err != nil {
		return "", err
	}
	defer d.Release()
	o, err := d.CallRef(nResolved)
	if err != nil {
		return "", err
	}
	defer o.Release()
	return o.GetString(nTimeZone)
}

// NumberOptions says how to write a number.
type NumberOptions struct {
	Language string
	Style    string // "decimal", "percent", "currency" or "unit"
	Currency string // "EUR", "USD"...
	Unit     string // "kilometer-per-hour", "megabyte"...
	Notation string // "compact" for 1.2K, "scientific"...
	// Fraction is the number of digits after the point, if not nil.
	Fraction *int
}

// Number writes a number.
func Number(v float64, o NumberOptions) (string, error) {
	var f core.Fields
	add(&f, nStyle, o.Style)
	add(&f, nCurrency, o.Currency)
	add(&f, nUnit, o.Unit)
	add(&f, nNotation, o.Notation)
	if o.Fraction != nil {
		f.Add(nMinFraction, core.Int(*o.Fraction))
		f.Add(nMaxFraction, core.Int(*o.Fraction))
	}
	n, err := construct(nNumber, o.Language, f)
	if err != nil {
		return "", err
	}
	defer n.Release()
	return n.CallString(nFormat, core.Float(v))
}

// Relative writes a duration from now, such as "in 3 days", "yesterday" for -1
// and "day". The units are "year", "month", "week", "day", "hour", "minute" and
// "second".
func Relative(v int, unit string) (string, error) {
	var f core.Fields
	f.Add(nNumeric, core.String("auto"))
	r, err := construct(nRelative, "", f)
	if err != nil {
		return "", err
	}
	defer r.Release()
	return r.CallString(nFormat, core.Int(v), core.String(unit))
}

// List writes a list, such as "a, b and c".
func List(items ...string) (string, error) {
	l, err := construct(nList, "", nil)
	if err != nil {
		return "", err
	}
	defer l.Release()
	args := make([]core.Arg, len(items))
	for i, s := range items {
		args[i] = core.String(s)
	}
	return l.CallString(nFormat, core.Array(args...))
}

// Plural returns the form to use with a number: "one", "two", "few", "many",
// "other" or "zero", depending on the language.
func Plural(n float64) (string, error) {
	p, err := construct(nPlural, "", nil)
	if err != nil {
		return "", err
	}
	defer p.Release()
	return p.CallString(nSelect, core.Float(n))
}

// Collator compares texts in the order of a language. It must be released.
type Collator struct{ ref, compare core.Ref }

// NewCollator returns a Collator. With numeric, "2" is before "10".
func NewCollator(language string, numeric bool) (Collator, error) {
	var f core.Fields
	f.Add(nNumeric, core.Bool(numeric))
	r, err := construct(nCollator, language, f)
	if err != nil {
		return Collator{}, err
	}
	c, err := r.GetOwned(nCompare)
	return Collator{r, c}, err
}

// Compare returns a negative number if a is before b, 0 if they are equivalent
// and a positive number otherwise, for example for slices.SortFunc.
func (c Collator) Compare(a, b string) int {
	r, err := c.compare.Invoke(core.String(a), core.String(b))
	if err != nil {
		return 0
	}
	defer r.Release()
	v, _ := r.Float()
	return int(v)
}

// Release frees the Collator.
func (c Collator) Release() { c.ref.Release() }

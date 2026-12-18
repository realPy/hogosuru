// Package locale writes dates and numbers as the user expects, in their
// language and time zone, with the API Intl of the browser.
//
//	locale.Date(t, locale.DateOptions{DateStyle: "long", TimeStyle: "short"})
//	locale.Number(1234.5, locale.NumberOptions{Style: "currency", Currency: "EUR"})
//
// By default, the language is the one of the browser. An invalid option gives
// an error.
package locale

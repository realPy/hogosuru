//go:build js && wasm

// Command list measures ui.List with the operations of js-framework-benchmark,
// script time only.
package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
)

type item struct {
	id    int
	label string
}

var last int

func build(n int) []item {
	l := make([]item, n)
	for i := range l {
		last++
		l[i] = item{last, "pretty red table " + strconv.Itoa(last)}
	}
	return l
}

func check(err error) {
	if err != nil {
		fmt.Println("list:", err)
		os.Exit(1)
	}
}

func main() {
	items, selected := signal.NewFunc([]item(nil), nil), signal.New(0)
	table, body := dom.NewTable(), dom.NewTbody()
	check(table.Append(body))
	check(dom.Doc().Body().Append(table))
	check(ui.Run(body, ui.Func(func(c *ui.Context) error {
		l := ui.NewList[item, int](`<tr $><td><!--$--></td><td><a $><!--$--></a></td><td><a $>x</a></td><td></td></tr>`)
		l.Attr(0, "class", func(i item) string {
			if i.id == selected.Get() {
				return "danger"
			}
			return ""
		})
		l.Text(1, func(i item) string { return strconv.Itoa(i.id) })
		l.Text(3, func(i item) string { return i.label })
		l.On(2, "click", func(i item, _ dom.Event) { selected.Set(i.id) })
		l.On(4, "click", func(i item, _ dom.Event) {
			items.Update(func(l []item) []item { return slices.DeleteFunc(l, func(j item) bool { return j.id == i.id }) })
		})
		return l.Mount(c, body, func(i item) int { return i.id }, items.Get)
	})))
	measure := func(name string, rows, want int, f func()) {
		const runs = 15
		d := make([]float64, runs)
		for i := range d {
			items.Set(nil)
			items.Set(build(rows))
			start := time.Now()
			f()
			d[i] = float64(time.Since(start)) / 1e6
		}
		if n := body.ChildElementCount(); n != want {
			check(fmt.Errorf("%s: %d rows", name, n))
		}
		slices.Sort(d)
		fmt.Printf("%-28s %8.2f ms\n", name, d[runs/2])
	}
	edit := func(f func(l []item) []item) func() {
		return func() { items.Set(f(slices.Clone(items.Peek()))) }
	}
	for range 2 {
		measure("create 1000 rows", 0, 1000, func() { items.Set(build(1000)) })
		measure("replace 1000 rows", 1000, 1000, func() { items.Set(build(1000)) })
		measure("update every 10th row", 1000, 1000, edit(func(l []item) []item {
			for i := 0; i < len(l); i += 10 {
				l[i].label += " !!!"
			}
			return l
		}))
		measure("select a row", 1000, 1000, func() { selected.Set(items.Peek()[500].id) })
		measure("swap 2 rows", 1000, 1000, edit(func(l []item) []item { l[1], l[998] = l[998], l[1]; return l }))
		measure("remove a row", 1000, 999, edit(func(l []item) []item { return slices.Delete(l, 500, 501) }))
		measure("append 1000 rows", 1000, 2000, func() { items.Set(append(slices.Clone(items.Peek()), build(1000)...)) })
		measure("clear 1000 rows", 1000, 0, func() { items.Set(nil) })
		fmt.Println()
	}
}

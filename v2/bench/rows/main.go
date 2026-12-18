//go:build js && wasm

// Command rows measures the creation of a table of 1000 rows with plain
// JavaScript, hogosuru v1, syscall/js and hogosuru v2. Only the script time is
// measured, not the layout.
//
// With -max, it fails if a v2 template is more than that many times slower than
// the JavaScript one. A ratio depends much less on the machine than a duration.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"syscall/js"
	"time"

	"github.com/realPy/hogosuru/base/baseobject"
	"github.com/realPy/hogosuru/base/document"
	"github.com/realPy/hogosuru/base/node"
	"github.com/realPy/hogosuru/v2/core"
)

const rows = 1000

var ids, labels [rows]string

const reference = `(() => {
  const ids = [...Array(1000)].map((_, i) => String(i + 1)), labels = ids.map((_, i) => "pretty red téble " + i);
  const t = document.createElement("template");
  t.innerHTML = "<tr><td> </td><td><a> </a></td><td>x</td></tr>";
  const row = t.content.firstChild;
  const create = (tb) => {
    for (let i = 0; i < 1000; i++) {
      const tr = document.createElement("tr");
      [ids[i], labels[i], "x"].forEach((s, c) => {
        const td = document.createElement("td");
        if (c === 1) {
          const a = document.createElement("a");
          a.textContent = s;
          td.appendChild(a);
        } else td.textContent = s;
        tr.appendChild(td);
      });
      tb.appendChild(tr);
    }
  };
  const clone = (tb) => {
    for (let i = 0; i < 1000; i++) {
      const r = document.importNode(row, true), td = r.firstChild;
      td.firstChild.nodeValue = ids[i];
      td.nextSibling.firstChild.firstChild.nodeValue = labels[i];
      tb.appendChild(r);
    }
  };
  return [create, clone];
})()`

func check(err error) {
	if err != nil {
		fmt.Println("rows:", err)
		os.Exit(1)
	}
}

func must[T any](v T, err error) T {
	check(err)
	return v
}

func main() {
	limit := flag.Float64("max", 0, "maximum ratio between v2 and JavaScript, 0 for none")
	flag.Parse()
	for i := range rows {
		ids[i] = strconv.Itoa(i + 1)
		labels[i] = "pretty red téble " + strconv.Itoa(i)
	}

	doc := js.Global().Get("document")
	table := doc.Call("createElement", "table")
	tbody := doc.Call("createElement", "tbody")
	tbody.Set("id", "rows")
	table.Call("appendChild", tbody)
	doc.Get("body").Call("appendChild", table)

	// Returns the median, in ms, after checking the result.
	measure := func(name string, f func()) float64 {
		const runs = 21
		d := make([]float64, runs)
		for i := range d {
			tbody.Set("textContent", "")
			start := time.Now()
			f()
			d[i] = float64(time.Since(start)) / 1e6
		}
		n, last := tbody.Get("childNodes").Length(), tbody.Get("lastChild").Get("textContent").String()
		if n != rows || last != ids[rows-1]+labels[rows-1]+"x" {
			check(fmt.Errorf("%s: wrong table: %d rows, last %q", name, n, last))
		}
		slices.Sort(d)
		fmt.Printf("%-28s %8.2f ms\n", name, d[runs/2])
		return d[runs/2]
	}

	ref := js.Global().Call("eval", reference)
	create, clone := ref.Index(0), ref.Index(1)
	v1, v2 := v1(), v2()
	var ratio float64
	for pass := range 2 { // the first one warms up
		fmt.Println("pass", pass+1)
		measure("JavaScript createElement", func() { create.Invoke(tbody) })
		base := measure("JavaScript template", func() { clone.Invoke(tbody) })
		measure("hogosuru v1", v1)
		measure("syscall/js", func() { raw(doc, tbody) })
		measure("hogosuru v2 createElement", v2.create)
		ratio = measure("hogosuru v2 template", v2.template) / base
	}
	fmt.Printf("v2 template / JavaScript template: %.2f\n", ratio)
	if *limit > 0 && ratio > *limit {
		check(fmt.Errorf("ratio above the limit of %.2f", *limit))
	}
}

func raw(doc, tbody js.Value) {
	for i := range rows {
		tr := doc.Call("createElement", "tr")
		for c, s := range [...]string{ids[i], labels[i], "x"} {
			td := doc.Call("createElement", "td")
			if c == 1 {
				a := doc.Call("createElement", "a")
				a.Set("textContent", s)
				td.Call("appendChild", a)
			} else {
				td.Set("textContent", s)
			}
			tr.Call("appendChild", td)
		}
		tbody.Call("appendChild", tr)
	}
}

func v1() func() {
	baseobject.SetSyscall()
	d := must(document.New())
	body := must(d.GetElementById("rows"))
	add := func(parent, child node.Node) { check(parent.AppendChild(child)) }
	return func() {
		for i := range rows {
			tr := must(d.CreateElement("tr"))
			for c, s := range [...]string{ids[i], labels[i], "x"} {
				td := must(d.CreateElement("td"))
				if c == 1 {
					a := must(d.CreateElement("a"))
					check(a.SetTextContent(s))
					add(td.Node, a.Node)
				} else {
					check(td.SetTextContent(s))
				}
				add(tr.Node, td.Node)
			}
			add(body.Node, tr.Node)
		}
	}
}

var (
	nCreate = core.N("createElement")
	nAppend = core.N("appendChild")
	nText   = core.N("textContent")
	nByID   = core.N("getElementById")
)

type benchV2 struct{ create, template func() }

func v2() benchV2 {
	body := must(core.Document.CallRef(nByID, core.String("rows")))
	element := func(tag string) core.Ref { return must(core.Document.CallRef(nCreate, core.String(tag))) }
	tpl := must(core.NewTemplate("<tr><td><!--$--></td><td><a><!--$--></a></td><td>x</td></tr>"))
	var b core.Batch
	return benchV2{
		create: func() {
			for i := range rows {
				tr := element("tr")
				for c, s := range [...]string{ids[i], labels[i], "x"} {
					td := element("td")
					if c == 1 {
						a := element("a")
						check(a.SetString(nText, s))
						check(td.Call(nAppend, a.Arg()))
						a.Release()
					} else {
						check(td.SetString(nText, s))
					}
					check(tr.Call(nAppend, td.Arg()))
					td.Release()
				}
				check(body.Call(nAppend, tr.Arg()))
				tr.Release()
			}
		},
		template: func() {
			for i := range rows {
				b.CloneInto(tpl, body)
				b.SlotText(0, ids[i])
				b.SlotText(1, labels[i])
			}
			check(b.Flush())
		},
	}
}

//go:build js && wasm

package core

import (
	"unicode/utf8"
	"unsafe"
)

// Template is a parsed HTML fragment, cheap to clone.
type Template struct {
	ref   Ref
	slots uint32
}

// NewTemplate parses html, which must have exactly one root element. Its
// dynamic parts are slots, numbered from 0 in document order: the comment
// <!--$--> is a text slot, and an element with the attribute $ is itself a slot.
//
//	<tr $><td><!--$--></td></tr>
//
// html is trusted: never build it from user data, use a slot.
func NewTemplate(html string) (Template, error) {
	out := alloc()
	n := jsTemplate(uint32(out), html)
	if err := check(); err != nil {
		recycle(out)
		return Template{}, err
	}
	return Template{out, n}, nil
}

// Slots returns the number of slots.
func (t Template) Slots() int { return int(t.slots) }

// Release frees the template; its clones remain.
func (t Template) Release() { t.ref.Release() }

// Batch records DOM operations and runs them in a single call. Nothing happens,
// and the refs it returns are not usable outside of it, until Flush.
//
// The Slot methods apply to the last clone recorded since the last Flush.
type Batch struct {
	ops  []uint32
	text []byte
}

const (
	opClone = iota + 1
	opCloneInto
	opSlotText
	opSlotRef
	opSlotAttr
	opText
	opAttr
	opRemoveAttr
	opAppend
	opInsert
	opRemove
	opRelease
	opElement
	opTextNode
	opPropString
	opPropBool
	opCloneSlot
)

// str records s and returns its length in UTF-16 units: the whole text is
// decoded at once, then cut by JavaScript.
func (b *Batch) str(s string) uint32 {
	i := 0
	for i < len(s) && s[i] < utf8.RuneSelf {
		i++
	}
	if i == len(s) {
		b.text = append(b.text, s...)
		return uint32(len(s))
	}
	// Go and JavaScript do not replace invalid UTF-8 by the same number of
	// characters, so it must be replaced here for the lengths to match.
	n := uint32(0)
	for _, r := range s {
		b.text = utf8.AppendRune(b.text, r)
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// Clone copies t and returns the root of the copy.
func (b *Batch) Clone(t Template) Ref {
	r := alloc()
	b.ops = append(b.ops, opClone, uint32(t.ref), uint32(r))
	return r
}

// CloneInto copies t at the end of parent. It is faster than Clone when the
// root is not needed afterwards.
func (b *Batch) CloneInto(t Template, parent Ref) {
	b.ops = append(b.ops, opCloneInto, uint32(t.ref), uint32(parent))
}

// SlotText sets the text of a slot.
func (b *Batch) SlotText(slot int, s string) {
	b.ops = append(b.ops, opSlotText, uint32(slot), b.str(s))
}

// SlotRef returns the node of a slot, to update it later.
func (b *Batch) SlotRef(slot int) Ref {
	r := alloc()
	b.ops = append(b.ops, opSlotRef, uint32(slot), uint32(r))
	return r
}

// CloneSlot returns the node of a slot of root, an earlier clone of t whose
// structure has not been changed.
func (b *Batch) CloneSlot(t Template, root Ref, slot int) Ref {
	r := alloc()
	b.ops = append(b.ops, opCloneSlot, uint32(t.ref), uint32(root), uint32(slot), uint32(r))
	return r
}

// SlotAttr sets an attribute of an element slot.
func (b *Batch) SlotAttr(slot int, attr *Name, s string) {
	b.ops = append(b.ops, opSlotAttr, uint32(slot), attr.get(), b.str(s))
}

// Element creates an element.
func (b *Batch) Element(tag *Name) Ref {
	r := alloc()
	b.ops = append(b.ops, opElement, uint32(r), tag.get())
	return r
}

// TextNode creates a text node.
func (b *Batch) TextNode(s string) Ref {
	r := alloc()
	b.ops = append(b.ops, opTextNode, uint32(r), b.str(s))
	return r
}

// Text replaces the content of a node by a text.
func (b *Batch) Text(n Ref, s string) { b.ops = append(b.ops, opText, uint32(n), b.str(s)) }

// Attr sets an attribute.
func (b *Batch) Attr(n Ref, attr *Name, s string) {
	b.ops = append(b.ops, opAttr, uint32(n), attr.get(), b.str(s))
}

// RemoveAttr removes an attribute.
func (b *Batch) RemoveAttr(n Ref, attr *Name) {
	b.ops = append(b.ops, opRemoveAttr, uint32(n), attr.get())
}

// PropString sets a property such as value.
func (b *Batch) PropString(n Ref, prop *Name, s string) {
	b.ops = append(b.ops, opPropString, uint32(n), prop.get(), b.str(s))
}

// PropBool sets a property such as checked or disabled.
func (b *Batch) PropBool(n Ref, prop *Name, v bool) {
	b.ops = append(b.ops, opPropBool, uint32(n), prop.get(), b2u(v))
}

// Append adds child at the end of parent.
func (b *Batch) Append(parent, child Ref) {
	b.ops = append(b.ops, opAppend, uint32(parent), uint32(child))
}

// Insert adds child to parent, before the given node or at the end if Null.
func (b *Batch) Insert(parent, child, before Ref) {
	b.ops = append(b.ops, opInsert, uint32(parent), uint32(child), uint32(before))
}

// Remove detaches n from its parent. It does not release it.
func (b *Batch) Remove(n Ref) { b.ops = append(b.ops, opRemove, uint32(n)) }

// Release releases r at this point of the batch.
func (b *Batch) Release(r Ref) {
	if recycle(r) {
		b.ops = append(b.ops, opRelease, uint32(r))
		for _, c := range disown(r) {
			if c.f != nil {
				c.f()
			} else {
				b.Release(c.r)
			}
		}
	}
}

// Flush runs the recorded operations in order. It stops at the first error:
// the previous operations are done, the next ones are lost.
func (b *Batch) Flush() error {
	if len(b.ops) == 0 {
		return nil
	}
	// An operation can synchronously trigger a listener using this batch.
	ops, text := b.ops, b.text
	b.ops, b.text = nil, nil
	jsFlush(unsafe.Pointer(&ops[0]), uint32(len(ops)), unsafe.Pointer(unsafe.SliceData(text)), uint32(len(text)))
	err := check()
	if b.ops == nil {
		b.ops, b.text = ops[:0], text[:0]
	}
	return err
}

// The rope package provides an immutable, value-oriented Rope.
// Ropes allow large sequences of text to be manipulated efficiently.
package ropeg

import (
	"slices"
	"fmt"
)

const (
	maxDepth    = 64
	maxLeafSize = 4096
)

// A Rope is a data structure for storing long runs of text.
// Ropes are persistent: there is no way to modify an existing rope.
// Instead, all operations return a new rope with the requested changes.
//
// This persistence makes it easy to store old versions of a Rope just by holding on to old roots.
type Rope[T any] struct {
	content       []T
	length, depth int
	left, right   *Rope[T]
}

// Return a new empty rope.
func New[T any]() Rope[T] {
	return Rope[T]{}
}

// Return a new rope with the contents of string s.
func NewSlice[S ~[]T, T any](ss ...S) Rope[T] {
	r := Rope[T]{}
	for _, s := range ss {
		r.length += len(s)
	}
	r.content = make([]T, 0, r.length)
	for _, s := range ss {
		r.content = append(r.content, s...)
	}
	return r
}

// Notice that all of the methods take and return ropes by value.
// This is slightly less efficient than if we'd done pointers, but it
// seems cleaner from a "persistent data structure" point of view.

func (rope Rope[T]) concat(other Rope[T]) Rope[T] {
	switch {
	case rope.length == 0:
		return other
	case other.length == 0:
		return rope
	case rope.length+other.length <= maxLeafSize:
		return NewSlice(rope.SliceAll(), other.SliceAll())
	default:
		depth := rope.depth
		if other.depth > depth {
			depth = other.depth
		}
		return Rope[T]{
			length: rope.length + other.length,
			depth:  depth + 1,
			left:   &rope,
			right:  &other,
		}
	}
}

// Return a new rope that is the concatenation of this rope and the other rope.
func (rope Rope[T]) Append(other Rope[T]) Rope[T] {
	return rope.concat(other).rebalanceIfNeeded()
}

// Return a new rope that is the concatenation of this rope and string s.
func (rope Rope[T]) AppendSlice(other ...[]T) Rope[T] {
	return rope.Append(NewSlice(other...))
}

// Return a new rope with length bytes at offset deleted.
func (rope Rope[T]) Delete(offset, length int) Rope[T] {
	if length == 0 || offset == rope.length {
		return rope
	}

	left, right := rope.Split(offset)
	_, newRight := right.Split(length)
	return left.Append(newRight)
}

// Returns true if this rope is equal to other.
func (rope Rope[T]) EqualFunc(other Rope[T], eq func(T, T) bool) bool {
	if rope.length != other.length {
		return false
	}

	for i := 0; i < rope.length; i += maxLeafSize {
		if !slices.EqualFunc(rope.Slice(i, i+maxLeafSize), other.Slice(i, i+maxLeafSize), eq) {
			return false
		}
	}

	return true
}

func Equal[T comparable](r Rope[T], other Rope[T]) bool {
	return r.EqualFunc(other, func(a, b T) bool {
		return a == b
	})
}

// Return a new rope with the contents of other inserted at the given index.
func (rope Rope[T]) Insert(at int, other Rope[T]) Rope[T] {
	switch at {
	case 0:
		return other.Append(rope)
	case rope.length:
		return rope.Append(other)
	default:
		left, right := rope.Split(at)
		return left.concat(other).Append(right)
	}
}

// Return a new rope with the contents of string other inserted at the given index.
func (rope Rope[T]) InsertSlice(at int, other []T) Rope[T] {
	return rope.Insert(at, NewSlice(other))
}

// Return the length of the rope in bytes.
func (rope Rope[T]) Length() int {
	return rope.length
}

// Return a new version of this rope that is balanced for better performance.
// Generally speaking, this will be invoked automatically during the course of other operations and
// thus only needs to be called if you know you'll be generating a lot of unbalanced ropes.
func (rope Rope[T]) Rebalance() Rope[T] {
	if rope.isBalanced() {
		return rope
	}

	var leaves []Rope[T]
	rope.walk(func(node Rope[T]) {
		leaves = append(leaves, node)
	})

	return merge(leaves, 0, len(leaves))
}

// Return the bytes in [a, b)
func (rope Rope[T]) Slice(a, b int) []T {
	p := make([]T, b-a)
	n, _ := rope.ReadAt(p, int64(a))
	return p[:n]
}

func (rope Rope[T]) SliceAll() []T {
	return rope.Slice(0, rope.length)
}

// Returns two new ropes, one containing the content to the left of the given index and the other the content to the right.
func (rope Rope[T]) Split(at int) (Rope[T], Rope[T]) {
	switch {
	case rope.isLeaf():
		return NewSlice(rope.content[0:at]), NewSlice(rope.content[at:])

	case at == 0:
		return Rope[T]{}, rope

	case at == rope.length:
		return rope, Rope[T]{}

	case at < rope.left.length:
		left, right := rope.left.Split(at)
		return left, right.Append(*rope.right)

	case at > rope.left.length:
		left, right := rope.right.Split(at - rope.left.length)
		return rope.left.Append(left), right

	default:
		return *rope.left, *rope.right
	}
}

func (rope Rope[T]) isBalanced() bool {
	switch {
	case rope.isLeaf():
		return true
	case rope.depth >= len(fibonacci)-2:
		return false
	default:
		return fibonacci[rope.depth+2] <= rope.length
	}
}

func (rope Rope[T]) isLeaf() bool {
	return rope.left == nil
}

func (rope Rope[T]) leafForOffset(at int) (Rope[T], int) {
	switch {
	case rope.isLeaf():
		return rope, at
	case at < rope.left.length:
		return rope.left.leafForOffset(at)
	default:
		return rope.right.leafForOffset(at - rope.left.length)
	}
}

func (rope Rope[T]) rebalanceIfNeeded() Rope[T] {
	if rope.isBalanced() || abs(rope.left.depth-rope.right.depth) < maxDepth {
		return rope
	}

	return rope.Rebalance()
}

func (rope Rope[T]) walk(callback func(Rope[T])) {
	if rope.isLeaf() {
		callback(rope)
	} else {
		rope.left.walk(callback)
		rope.right.walk(callback)
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func merge[T any](leaves []Rope[T], start, end int) Rope[T] {
	length := end - start
	switch length {
	case 1:
		return leaves[start]
	case 2:
		return leaves[start].concat(leaves[start+1])
	default:
		mid := start + length/2
		return merge(leaves, start, mid).concat(merge(leaves, mid, end))
	}
}

var fibonacci []int

func init() {
	// The heurstic for whether a rope is balanced depends on the Fibonacci sequence;
	// we initialize the table of Fibonacci numbers here.
	first := 0
	second := 1

	for c := 0; c < maxDepth+3; c++ {
		next := 0
		if c <= 1 {
			next = c
		} else {
			next = first + second
			first = second
			second = next
		}
		fibonacci = append(fibonacci, next)
	}
}

// panics if i is not in rope
func (rope Rope[T]) At(i int) T {
	leaf, at := rope.leafForOffset(i)
	if at >= len(leaf.content) || at < 0 {
		panic(fmt.Errorf("Rope.At(%v): i %v not found in rope; at %v >= len(leaf.content) %v", i, i, at, len(leaf.content)))
	}
	return leaf.content[at]
}

func (rope Rope[T]) InsertVal(i int, val T) Rope[T] {
	return rope.InsertSlice(i, []T{val})
}

func (rope Rope[T]) Set(i int, val T) Rope[T] {
	return rope.Delete(i, 1).InsertVal(i, val)
}

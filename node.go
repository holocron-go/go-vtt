package vtt

import (
	"iter"
	"strconv"
	"strings"
	"time"
)

// NodeType is the kind of a WebVTT node object.
//
// refs: https://w3c.github.io/webvtt/#webvtt-node-object
type NodeType uint8

// The kinds of node: RootNode is the list of nodes the cue text parsing rules
// return, TextNode and TimestampNode are leaves, and the others are internal
// nodes of the tags of cue text.
const (
	RootNode      NodeType = iota // the list of nodes, the root
	ClassNode                     // <c>
	ItalicNode                    // <i>
	BoldNode                      // <b>
	UnderlineNode                 // <u>
	RubyNode                      // <ruby>
	RubyTextNode                  // <rt>
	VoiceNode                     // <v>
	LanguageNode                  // <lang>
	TextNode                      // text
	TimestampNode                 // <hh:mm:ss.ttt>
)

var nodeTypeNames = [...]string{
	RootNode: "Root", ClassNode: "Class", ItalicNode: "Italic", BoldNode: "Bold",
	UnderlineNode: "Underline", RubyNode: "Ruby", RubyTextNode: "RubyText", VoiceNode: "Voice",
	LanguageNode: "Language", TextNode: "Text", TimestampNode: "Timestamp",
}

func (t NodeType) String() string {
	if int(t) < len(nodeTypeNames) {
		return nodeTypeNames[t]
	}

	return "NodeType(" + strconv.Itoa(int(t)) + ")"
}

/*
Node is a WebVTT node object of a parsed cue text.

The children of a node are a list from FirstChild along NextSibling, each of
the node as its Parent. Children iterates them, and AppendChild and
RemoveChild change them and keep the links. A tree is walked by its own stack
rather than by recursion, as its depth is of the input and unbounded: Parent
is not followed, so a tree linked by hand need not set it but for Language.

Value is by the type: the text of a TextNode, the voice name of a VoiceNode,
the language of a LanguageNode, and the fallback language of the RootNode,
empty when there is none. Classes are the classes of an internal node, each
after a "." but the first, as of a start tag: "a.b" for <c.a.b>. Timestamp is
the time of a TimestampNode.

The nodes of a tree that ParseCueText returns are made in one block of memory,
which is kept as long as any of them is, and their strings may be parts of the
parsed text.

refs: https://w3c.github.io/webvtt/#webvtt-node-object
*/
type Node struct {
	Parent, FirstChild, NextSibling *Node

	Value     string
	Classes   string
	Timestamp time.Duration
	Type      NodeType
}

// Children iterates the children of n, in order.
func (n *Node) Children() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if !yield(child) {
				return
			}
		}
	}
}

// AppendChild adds child, which must have no parent and no siblings, as the
// last child of n. It walks the children of n to the last.
func (n *Node) AppendChild(child *Node) {
	if child.Parent != nil || child.NextSibling != nil {
		panic("vtt: AppendChild called for an attached child Node")
	}
	child.Parent = n
	if n.FirstChild == nil {
		n.FirstChild = child
		return
	}
	last := n.FirstChild
	for last.NextSibling != nil {
		last = last.NextSibling
	}
	last.NextSibling = child
}

// RemoveChild removes child, which must be a child of n, from the children of
// n. It walks the children of n to child.
func (n *Node) RemoveChild(child *Node) {
	if child.Parent != n {
		panic("vtt: RemoveChild called for a non-child Node")
	}
	if n.FirstChild == child {
		n.FirstChild = child.NextSibling
	} else {
		prev := n.FirstChild
		for prev.NextSibling != child {
			prev = prev.NextSibling
		}
		prev.NextSibling = child.NextSibling
	}
	child.Parent, child.NextSibling = nil, nil
}

// Language is the applicable language of n: the Value of the nearest of n and
// its ancestors that is a LanguageNode or the RootNode, empty when there is
// none.
func (n *Node) Language() string {
	for node := n; node != nil; node = node.Parent {
		if node.Type == LanguageNode || node.Type == RootNode {
			return node.Value
		}
	}

	return ""
}

// ClassList is Classes split at each ".", without the empty classes, nil when
// there is none.
func (n *Node) ClassList() []string {
	var list []string
	for class := range strings.SplitSeq(n.Classes, ".") {
		if class != "" {
			list = append(list, class)
		}
	}

	return list
}

// walk calls enter for n and each node under it in tree order, and leave for
// a node after its children when enter returns true for it. It keeps the
// nodes it is in on a stack of its own, rather than recursing or following
// Parent.
func (n *Node) walk(enter func(*Node) bool, leave func(*Node)) {
	var buf [16]*Node
	open := buf[:0]
	node := n
	for {
		if enter(node) {
			if node.FirstChild != nil {
				open = append(open, node)
				node = node.FirstChild
				continue
			}
			leave(node)
		}
		for node != n && node.NextSibling == nil && len(open) > 0 {
			node = open[len(open)-1]
			open = open[:len(open)-1]
			leave(node)
		}
		if node == n || node.NextSibling == nil {
			return
		}
		node = node.NextSibling
	}
}

// Text is the concatenation of the values of the text nodes of n, in tree
// order, n itself if it is one.
func (n *Node) Text() string {
	return n.text(false)
}

// ChapterTitle is Text without the text of ruby text nodes, as the WebVTT
// rules for extracting the chapter title give.
//
// refs: https://w3c.github.io/webvtt/#webvtt-rules-for-extracting-the-chapter-title
func (n *Node) ChapterTitle() string {
	return n.text(true)
}

func (n *Node) text(skipRubyText bool) string {
	var sb strings.Builder
	n.walk(func(node *Node) bool {
		switch {
		case node.Type == TextNode:
			sb.WriteString(node.Value)
			return false
		case skipRubyText && node.Type == RubyTextNode:
			return false
		default:
			return true
		}
	}, func(*Node) {})

	return sb.String()
}

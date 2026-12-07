package mint

import "strings"

// A tree view.
//
// A tree is the lines that belong to the row above it, drawn muted and
// joined to it by branches, as the tree command draws a folder:
//
//	! failing · problem
//	├ When: Sun 6 Dec 02:00
//	├ Stopped at "Run" (exit 1)
//	╰ Command: restic backup /data
//
// A line can have lines of its own, drawn one step further in. A line too
// long for the pane wraps under its own text, with the branch beside it
// carried down, so the shape of the tree holds at any width.

// TreeNode is one line of a tree, with the lines under it.
type TreeNode struct {
	Text     string
	Children []TreeNode
}

// Leaves makes tree lines, without lines of their own, from texts.
func Leaves(texts ...string) []TreeNode {
	out := make([]TreeNode, len(texts))
	for i, t := range texts {
		out[i] = TreeNode{Text: t}
	}
	return out
}

// Tree is a tree view row: the nodes, muted, each on a branch. Put it
// under the row it belongs to, such as a Heading. It cannot be selected.
// With no nodes it draws nothing.
func Tree(nodes ...TreeNode) Row {
	return Row{kind: "row", wtype: wtTree, tree: nodes}
}

// The branches: a line with more after it, the last line, the stem
// carried past a line to the ones after it, and none.
const (
	treeTee   = "├ "
	treeLast  = "╰ "
	treeStem  = "│ "
	treeBlank = "  "
)

// expandTree lays a tree out at width as muted lines, each led by its
// branches.
func expandTree(r Row, width int) []Row {
	var out []Row
	// A label's text has width-6 columns (see expand).
	textW := max(10, width-6)
	var walk func(nodes []TreeNode, lead string)
	walk = func(nodes []TreeNode, lead string) {
		for i, n := range nodes {
			last := i == len(nodes)-1
			branch, carry := treeTee, treeStem
			if last {
				branch, carry = treeLast, treeBlank
			}
			// The text's own wrapped lines hang under its first, with the
			// stem carried down beside them to the next sibling.
			lines := wrapLines(CleanLine(n.Text), max(4, textW-len([]rune(lead))-2))
			if len(lines) == 0 {
				lines = []string{""}
			}
			for j, l := range lines {
				pre := lead + branch
				if j > 0 {
					pre = lead + carry
				}
				out = append(out, Row{kind: "row", wtype: wtLabel, style: StyleCaption, label: strings.TrimRight(pre+l, " ")})
			}
			walk(n.Children, lead+carry)
		}
	}
	walk(r.tree, "")
	return out
}

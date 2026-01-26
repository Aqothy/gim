package buffer

/*
* rbtree properties
* 1. Node Color: Each node is either red or black.
* 2. Root Property: The root of the tree is always black.
* 3. Red Property: Red nodes cannot have red children (no two consecutive red nodes on any path).
* 4. Black Property: Every path from a node to its descendant null nodes (leaves) has the same number of black nodes.
* 5. Leaf Property: All leaves (NIL nodes) are black.
 */

// Tree delete removes references from the nodes in the tree to the current node, but doesnt remove current node's references to others, so fully clean up here for gc
func (n *Node) Detach() {
	n.left = nil
	n.right = nil
	n.parent = nil
}

// Next node in the in-order traversal, left -> node -> right
func (n *Node) Next(sentinel *Node) *Node {
	// if there is a right child then next is leftmost node in right subtree
	if n.right != sentinel {
		return leftMost(n.right, sentinel)
	}

	curr := n
	parent := n.parent

	// go up until we find a node that is a left child of its parent
	for parent != sentinel && curr == parent.right {
		curr = parent
		parent = parent.parent
	}
	return parent
}

// Prev node in the in-order traversal
func (n *Node) Prev(sentinel *Node) *Node {
	// if there is a left child then prev is rightmost node in left subtree
	if n.left != sentinel {
		return rightMost(n.left, sentinel)
	}

	curr := n
	parent := n.parent

	// go up until we find a node that is a right child of its parent
	for parent != sentinel && curr == parent.left {
		curr = parent
		parent = parent.parent
	}
	return parent
}

func leftMost(x *Node, sentinel *Node) *Node {
	for x.left != sentinel {
		x = x.left
	}
	return x
}

func rightMost(x *Node, sentinel *Node) *Node {
	for x.right != sentinel {
		x = x.right
	}
	return x
}

func (t *PieceTree) leftRotate(x *Node) {
	//      x                y
	//     / \              / \
	//    a   y      =>    x   c
	//       / \          / \
	//      b   c        a   b
	y := x.right
	// after rotation x is y's left child, so need to update y's metadata
	// will default to 0 if piece is nil
	y.sizeLeft += x.sizeLeft + x.piece.length
	y.lfLeft += x.lfLeft + x.piece.lineFeedCnt
	x.right = y.left

	if y.left != t.sentinel {
		y.left.parent = x
	}

	y.parent = x.parent

	if x.parent == t.sentinel {
		t.root = y
	} else if x == x.parent.left {
		x.parent.left = y
	} else {
		x.parent.right = y
	}

	y.left = x
	x.parent = y
}

func (t *PieceTree) rightRotate(y *Node) {
	//        y              x
	//       / \            / \
	//      x   c    =>    a   y
	//     / \                / \
	//    a   b              b   c
	x := y.left
	y.left = x.right

	if x.right != t.sentinel {
		x.right.parent = y
	}

	x.parent = y.parent

	y.sizeLeft -= x.sizeLeft + x.piece.length
	y.lfLeft -= x.lfLeft + x.piece.lineFeedCnt

	if y.parent == t.sentinel {
		t.root = x
	} else if y == y.parent.left {
		y.parent.left = x
	} else {
		y.parent.right = x
	}

	x.right = y
	y.parent = x
}

// func (t *PieceTree) Insert(key int) {
// 	// New nodes are always red. This may violate property 3 (no two reds in a row)
// 	// or property 2 (root node has to be black).
// 	z := &Node{
// 		key:    key,
// 		color:  red,
// 		left:   t.sentinel,
// 		right:  t.sentinel,
// 		parent: t.sentinel,
// 	}
//
// 	x := t.root
// 	y := t.sentinel
//
// 	// Standard BST insertion
// 	for x != t.sentinel {
// 		y = x
// 		if z.key < x.key {
// 			x = x.left
// 		} else {
// 			x = x.right
// 		}
// 	}
//
// 	z.parent = y
// 	if y == t.sentinel {
// 		t.root = z
// 	} else if z.key < y.key {
// 		y.left = z
// 	} else {
// 		y.right = z
// 	}
//
// 	t.insertFixup(z)
// }

func (t *PieceTree) insertFixup(z *Node) {
	t.updateTreeMetadata(z, z.piece.length, z.piece.lineFeedCnt)
	// Loop while parent is red (violation of property 3: red node cannot have red children)
	for z.parent.color == red {
		// Case: Parent is a left child of Grandparent
		if z.parent == z.parent.parent.left {
			uncle := z.parent.parent.right

			if uncle.color == red {
				// Case 1: Uncle is red.
				// Recolor parent, uncle, and grandparent.
				z.parent.color = black
				uncle.color = black
				z.parent.parent.color = red
				z = z.parent.parent // Move z up to check if grandparent's new red color causes issues
			} else {
				// Case 2: Uncle is black, and z is a right child.
				// Left rotate to turn it into Case 3 (z becomes a left child).
				if z == z.parent.right {
					z = z.parent
					t.leftRotate(z)
				}
				// Case 3: Uncle is black, and z is a left child.
				// Recolor parent and grandparent, then right rotate grandparent.
				z.parent.color = black
				z.parent.parent.color = red
				t.rightRotate(z.parent.parent)
			}
		} else {
			// Mirror Case: Parent is a right child of Grandparent
			uncle := z.parent.parent.left

			if uncle.color == red {
				z.parent.color = black
				uncle.color = black
				z.parent.parent.color = red
				z = z.parent.parent
			} else {
				if z == z.parent.left {
					z = z.parent
					t.rightRotate(z)
				}
				z.parent.color = black
				z.parent.parent.color = red
				t.leftRotate(z.parent.parent)
			}
		}
	}

	t.root.color = black // Property 2: Root must always be black
}

// Replaces subtree rooted at u with subtree rooted at v.
// Only modifies v's parent and u's parent's child pointer.
func (t *PieceTree) transplant(u, v *Node) {
	if u.parent == t.sentinel {
		t.root = v
	} else if u == u.parent.left {
		u.parent.left = v
	} else {
		u.parent.right = v
	}
	if v != t.sentinel {
		v.parent = u.parent
	}
}

func (t *PieceTree) updateTreeMetadata(x *Node, delta int, lineFeedCntDelta int) {
	// update tree length and lineCnt
	t.length += delta
	t.lineCnt += lineFeedCntDelta

	// update sizeLeft and lfLeft for all ancestor nodes
	for x != t.root && x != t.sentinel {
		if x.parent.left == x {
			x.parent.sizeLeft += delta
			x.parent.lfLeft += lineFeedCntDelta
		}
		x = x.parent
	}
}

func (t *PieceTree) RbDelete(z *Node) {
	removedColor := z.color // if we remove black, we must fixup; removing red preserves invariants
	var x *Node             // x is the node that moves into z's (or its successor's) original position
	var xParent *Node       // explicitly track x's parent to not modify sentinel node

	// Case 1 & 2: Node has 0 or 1 child
	if z.left == t.sentinel {
		x = z.right
		xParent = z.parent
		t.updateTreeMetadata(z, -z.piece.length, -z.piece.lineFeedCnt)
		t.transplant(z, x)
	} else if z.right == t.sentinel {
		x = z.left
		xParent = z.parent
		t.updateTreeMetadata(z, -z.piece.length, -z.piece.lineFeedCnt)
		t.transplant(z, x)
	} else {
		// Case 3: Node has 2 children.
		// Find the successor y (smallest in the right subtree).
		y := leftMost(z.right, t.sentinel)
		removedColor = y.color // y's color is effectively "removed" from its original position
		x = y.right            // x moves into y's original position

		directSuccessor := y.parent == z
		if directSuccessor {
			// Successor is the immediate right child.
			// When y moves to z's position, it will become x's parent.
			xParent = y
		} else {
			// Successor is deeper in the tree.
			xParent = y.parent
			t.transplant(y, x)
			xParent.sizeLeft -= y.piece.length
			xParent.lfLeft -= y.piece.lineFeedCnt
			t.updateTreeMetadata(xParent, -y.piece.length, -y.piece.lineFeedCnt)
		}
		t.transplant(z, y)
		y.left = z.left
		if y.left != t.sentinel {
			y.left.parent = y
		}
		if !directSuccessor {
			y.right = z.right
			y.right.parent = y
		}
		y.color = z.color
		y.sizeLeft = z.sizeLeft
		y.lfLeft = z.lfLeft
		if directSuccessor {
			t.updateTreeMetadata(y, -z.piece.length, -z.piece.lineFeedCnt)
		} else {
			t.updateTreeMetadata(y, y.piece.length-z.piece.length, y.piece.lineFeedCnt-z.piece.lineFeedCnt)
		}
	}
	z.Detach()

	// If a black node was removed, the black-height property is violated.
	// We fix it starting from node x.
	if removedColor == black {
		t.deleteFixup(x, xParent)
	}
}

func (t *PieceTree) deleteFixup(node *Node, parent *Node) {
	// Loop until we reach the root (every path has 1 less black height) or find a red node we can color black to restore black-height
	for node != t.root && node.color == black {
		if node == parent.left {
			sibling := parent.right

			// Case 1: sibling is red
			// Recolor sibling and parent, then perform a left rotation on parent.
			if sibling.color == red {
				sibling.color = black
				parent.color = red
				t.leftRotate(parent)
				sibling = parent.right
			}

			// Case 2: sibling is black, and both its children are black
			// Make sibling red now both paths through parent have one less black node.
			if sibling.left.color == black && sibling.right.color == black {
				sibling.color = red
				node = parent
				parent = node.parent
			} else {
				// Case 3: sibling is black, sibling.left is red, sibling.right is black
				// Preps for case 4, turning sibling right red
				if sibling.right.color == black {
					sibling.left.color = black
					sibling.color = red
					t.rightRotate(sibling)
					sibling = parent.right
				}

				// Case 4: sibling is black, sibling.right is red
				sibling.color = parent.color
				parent.color = black
				sibling.right.color = black
				t.leftRotate(parent)
				node = t.root // Requirement satisfied, exit loop
			}
		} else {
			// Mirror Case: node is a right child
			sibling := parent.left

			if sibling.color == red {
				sibling.color = black
				parent.color = red
				t.rightRotate(parent)
				sibling = parent.left
			}

			if sibling.right.color == black && sibling.left.color == black {
				sibling.color = red
				node = parent
				parent = node.parent
			} else {
				if sibling.left.color == black {
					sibling.right.color = black
					sibling.color = red
					t.leftRotate(sibling)
					sibling = parent.left
				}
				sibling.color = parent.color
				parent.color = black
				sibling.left.color = black
				t.rightRotate(parent)
				node = t.root
			}
		}
	}
	node.color = black
}

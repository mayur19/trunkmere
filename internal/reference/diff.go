package reference

// Match returns, for every line of b, the index of the line of a it was
// kept from, or -1 if it was inserted. The kept lines form a longest common
// subsequence found by a greedy search over edit distance: for each
// distance d it extends every diagonal as far as equal lines allow, and it
// stops at the first d that reaches the end of both inputs.
//
// Ties between equally short edit scripts are broken in one fixed way (see
// SPEC.md, "Blame"): at each step a deletion from a is preferred over an
// insertion from b unless the insertion reaches further along a. Blame
// answers depend on this rule, so the server's diff must follow it.
func Match(a, b []string) []int {
	out := make([]int, len(b))
	for i := range out {
		out[i] = -1
	}
	// Common prefix and suffix are kept without searching.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		out[pre] = pre
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		out[len(b)-1-suf] = len(a) - 1 - suf
		suf++
	}
	a2, b2 := a[pre:len(a)-suf], b[pre:len(b)-suf]
	for j, i := range search(a2, b2) {
		if i >= 0 {
			out[pre+j] = pre + i
		}
	}
	return out
}

func search(a, b []string) []int {
	n, m := len(a), len(b)
	out := make([]int, m)
	for i := range out {
		out[i] = -1
	}
	if n == 0 || m == 0 {
		return out
	}
	max := n + m
	// trace[d] holds the furthest x reached on diagonals -d..d (k = x - y).
	var trace [][]int
	prev := []int{0} // d = -1 pseudo-row, diagonal 1 maps here
	var dEnd, kEnd int
	found := false
	for d := 0; d <= max && !found; d++ {
		cur := make([]int, 2*d+1)
		for k := -d; k <= d; k += 2 {
			var x int
			get := func(kk int) int { // furthest x on diagonal kk at d-1
				idx := kk + (d - 1)
				if d == 0 {
					return 0
				}
				return prev[idx]
			}
			if d == 0 {
				x = 0
			} else if k == -d || (k != d && get(k-1) < get(k+1)) {
				x = get(k + 1) // insertion: move down in b
			} else {
				x = get(k-1) + 1 // deletion: move right in a
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			cur[k+d] = x
			if x >= n && y >= m {
				dEnd, kEnd, found = d, k, true
				break
			}
		}
		trace = append(trace, cur)
		prev = cur
	}
	// Walk the trace backwards and record the diagonal runs (kept lines).
	x, y := n, m
	for d := dEnd; d >= 0; d-- {
		k := x - y
		var pk int
		if d == 0 {
			pk = 0
		} else {
			p := trace[d-1]
			at := func(kk int) int { return p[kk+(d-1)] }
			if k == -d || (k != d && at(k-1) < at(k+1)) {
				pk = k + 1
			} else {
				pk = k - 1
			}
		}
		var sx int
		if d == 0 {
			sx = 0
		} else {
			sx = trace[d-1][pk+(d-1)]
		}
		sy := sx - pk
		// Starting point of this step's snake.
		startX, startY := sx, sy
		if d > 0 {
			if pk == k+1 {
				startY = sy + 1 // insertion
			} else {
				startX = sx + 1 // deletion
			}
		}
		for x > startX && y > startY {
			x--
			y--
			out[y] = x
		}
		x, y = sx, sy
	}
	_ = kEnd
	return out
}

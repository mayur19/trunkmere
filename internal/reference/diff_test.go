package reference

import (
	"strings"
	"testing"
)

func lcsLen(a, b []string) int {
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] > dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	return dp[0][0]
}

func check(t *testing.T, a, b []string) {
	t.Helper()
	m := Match(a, b)
	kept, last := 0, -1
	for j, i := range m {
		if i < 0 {
			continue
		}
		if i <= last || a[i] != b[j] {
			t.Fatalf("bad match %v for %q -> %q", m, a, b)
		}
		last = i
		kept++
	}
	if want := lcsLen(a, b); kept != want {
		t.Fatalf("kept %d lines, longest common subsequence is %d (%q -> %q)", kept, want, a, b)
	}
}

func TestMatchSmall(t *testing.T) {
	cases := [][2]string{
		{"", ""}, {"a", ""}, {"", "a"}, {"abc", "abc"}, {"abc", "axc"},
		{"abcabba", "cbabac"}, {"aaaa", "aa"}, {"xaxbx", "abx"}, {"abcd", "dcba"},
		{"aabbaabb", "abab"}, {"x", "y"},
	}
	for _, c := range cases {
		check(t, strings.Split(c[0], ""), strings.Split(c[1], ""))
	}
}

func TestMatchExhaustive(t *testing.T) {
	alpha := []string{"a", "b", "c"}
	var gen func(n int) [][]string
	gen = func(n int) [][]string {
		if n == 0 {
			return [][]string{nil}
		}
		var out [][]string
		for _, s := range gen(n - 1) {
			for _, c := range alpha {
				out = append(out, append(append([]string(nil), s...), c))
			}
		}
		return out
	}
	var all [][]string
	for n := 0; n <= 4; n++ {
		all = append(all, gen(n)...)
	}
	for _, a := range all {
		for _, b := range all {
			check(t, a, b)
		}
	}
}

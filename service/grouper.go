package service

import (
	"fmt"
	"sort"

	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

// MutationGroup is a set of mutations deployed together, and the tests
// that cover any of them.  TestMethods is nil for a single mutation on a
// line no test covers.
type MutationGroup struct {
	Mutations   []*mutator.Mutation
	TestMethods *TestSet
}

// Grouping is the result of the grouping heuristic.
type Grouping struct {
	Groups []MutationGroup
	// LowerBound is the size of the largest set of mutations that share
	// one test: no grouping has fewer groups.
	LowerBound int
	Adjacency  [][]int
	Witness    []int
	Coloring   []int
	Tests      []*TestSet
}

// GroupMutations puts mutations whose covering tests are disjoint in the
// same group, so that one deployment and one test run evaluate several
// mutants.  Two mutations conflict when a test covers both.  The groups
// are the colors of a DSATUR coloring of the conflict graph: the uncolored
// mutation with the most distinct colors among its neighbors is colored
// next, with the lowest color no neighbor has.
func GroupMutations(mutations []*mutator.Mutation, testMethodsPerLine *LineTests) Grouping {
	n := len(mutations)
	tests := make([]*TestSet, n)
	for index, mutation := range mutations {
		tests[index] = testMethodsPerLine.Get(mutation.Start.GetLine())
		if tests[index] == nil {
			tests[index] = NewTestSet()
		}
	}
	adjacency := BuildAdjacency(tests)
	degree := make([]int, n)
	for index, neighbors := range adjacency {
		degree[index] = len(neighbors)
	}
	witness := lowerBoundClique(tests)

	color := make([]int, n)
	saturation := make([]int, n)
	neighborColors := make([]map[int]bool, n)
	for index := range color {
		color[index] = -1
		neighborColors[index] = map[int]bool{}
	}
	propagate := func(vertex, vertexColor int) {
		for _, neighbor := range adjacency[vertex] {
			if color[neighbor] == -1 && !neighborColors[neighbor][vertexColor] {
				neighborColors[neighbor][vertexColor] = true
				saturation[neighbor]++
			}
		}
	}
	for k, vertex := range witness {
		color[vertex] = k
		propagate(vertex, k)
	}
	for step := 0; step < n-len(witness); step++ {
		pick := -1
		for index := range color {
			if color[index] != -1 {
				continue
			}
			if pick == -1 || saturation[index] > saturation[pick] || (saturation[index] == saturation[pick] && degree[index] > degree[pick]) {
				pick = index
			}
		}
		chosen := 0
		for neighborColors[pick][chosen] {
			chosen++
		}
		color[pick] = chosen
		propagate(pick, chosen)
	}
	return Grouping{
		Groups:     AssembleGroups(mutations, tests, color),
		LowerBound: len(witness),
		Adjacency:  adjacency,
		Witness:    witness,
		Coloring:   color,
		Tests:      tests,
	}
}

// lowerBoundClique returns the indices of the largest set of mutations
// covered by one test, the first such set in the order tests are met.
func lowerBoundClique(tests []*TestSet) []int {
	var order []string
	buckets := map[string][]int{}
	for index, set := range tests {
		for _, id := range set.IDs() {
			if _, ok := buckets[id]; !ok {
				order = append(order, id)
			}
			buckets[id] = append(buckets[id], index)
		}
	}
	var best []int
	for _, id := range order {
		if len(buckets[id]) > len(best) {
			best = buckets[id]
		}
	}
	sorted := append([]int{}, best...)
	sort.Ints(sorted)
	return sorted
}

// AssembleGroups builds the groups of a coloring: group c holds the
// mutations of color c and the union of their tests.
func AssembleGroups(mutations []*mutator.Mutation, tests []*TestSet, color []int) []MutationGroup {
	var groups []MutationGroup
	for index, mutation := range mutations {
		c := color[index]
		for len(groups) <= c {
			groups = append(groups, MutationGroup{TestMethods: NewTestSet()})
		}
		groups[c].Mutations = append(groups[c].Mutations, mutation)
		for _, id := range tests[index].IDs() {
			groups[c].TestMethods.Add(id)
		}
	}
	return groups
}

// BuildAdjacency returns the conflict graph: i and j are neighbors when a
// test is in both tests[i] and tests[j].
func BuildAdjacency(tests []*TestSet) [][]int {
	n := len(tests)
	adjacency := make([][]int, n)
	for i := range adjacency {
		adjacency[i] = []int{}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if intersects(tests[i], tests[j]) {
				adjacency[i] = append(adjacency[i], j)
				adjacency[j] = append(adjacency[j], i)
			}
		}
	}
	return adjacency
}

func intersects(a, b *TestSet) bool {
	small, large := a, b
	if a.Len() > b.Len() {
		small, large = b, a
	}
	for _, id := range small.IDs() {
		if large.Has(id) {
			return true
		}
	}
	return false
}

// TryKColoring searches a coloring of the graph with k colors in which
// the vertices of witness keep the colors 0, 1, ...  It returns nil when
// there is none.  The search colors the uncolored vertex with the most
// distinct neighbor colors first and abandons a choice that leaves a
// neighbor without a free color.
func TryKColoring(adjacency [][]int, n, k int, witness []int) []int {
	if k < len(witness) {
		return nil
	}
	color := make([]int, n)
	for index := range color {
		color[index] = -1
	}
	for index, vertex := range witness {
		color[vertex] = index
	}
	degree := make([]int, len(adjacency))
	for index, neighbors := range adjacency {
		degree[index] = len(neighbors)
	}
	return backtrack(adjacency, k, color, degree)
}

func usedColors(neighbors []int, color []int) map[int]bool {
	used := map[int]bool{}
	for _, neighbor := range neighbors {
		if color[neighbor] != -1 {
			used[color[neighbor]] = true
		}
	}
	return used
}

func backtrack(adjacency [][]int, k int, color []int, degree []int) []int {
	pick, pickSaturation := -1, -1
	for vertex := range color {
		if color[vertex] != -1 {
			continue
		}
		saturation := len(usedColors(adjacency[vertex], color))
		if pick == -1 || saturation > pickSaturation || (saturation == pickSaturation && degree[vertex] > degree[pick]) {
			pick, pickSaturation = vertex, saturation
		}
	}
	if pick == -1 {
		return append([]int{}, color...)
	}
	used := usedColors(adjacency[pick], color)
	if len(used) >= k {
		return nil
	}
	for c := 0; c < k; c++ {
		if used[c] {
			continue
		}
		color[pick] = c
		stranded := false
		for _, neighbor := range adjacency[pick] {
			if color[neighbor] == -1 && len(usedColors(adjacency[neighbor], color)) >= k {
				stranded = true
				break
			}
		}
		if !stranded {
			if result := backtrack(adjacency, k, color, degree); result != nil {
				return result
			}
		}
	}
	color[pick] = -1
	return nil
}

// SolveColoringInput is the input of SolveColoring.
type SolveColoringInput struct {
	Adjacency      [][]int
	N              int
	LowerBound     int
	DsaturColors   int
	Witness        []int
	DsaturColoring []int
}

// SolveColoringResult is the coloring with the fewest colors found.
type SolveColoringResult struct {
	Coloring   []int
	LowerBound int
	Optimal    bool
}

// SolveColoring searches, by bisection between the lower bound and the
// number of colors of the heuristic, the smallest number of colors for
// which TryKColoring finds a coloring.
func SolveColoring(input SolveColoringInput) (SolveColoringResult, error) {
	if input.LowerBound < len(input.Witness) {
		return SolveColoringResult{}, fmt.Errorf("solveColoring: lowerBound=%d is below witness size %d", input.LowerBound, len(input.Witness))
	}
	lo, hi := input.LowerBound, input.DsaturColors
	best := append([]int{}, input.DsaturColoring...)
	for lo < hi {
		k := (lo + hi) / 2
		if coloring := TryKColoring(input.Adjacency, input.N, k, input.Witness); coloring != nil {
			best = coloring
			hi = k
		} else {
			lo = k + 1
		}
	}
	return SolveColoringResult{Coloring: best, LowerBound: lo, Optimal: lo == hi}, nil
}

// DecideExactOutcome reports whether the exact coloring has fewer colors
// than the heuristic, and the text appended to the grouping message.
func DecideExactOutcome(exact SolveColoringResult, dsaturColors int) (useExact bool, suffix string) {
	exactColors := 0
	for _, c := range exact.Coloring {
		if c+1 > exactColors {
			exactColors = c + 1
		}
	}
	if exactColors < dsaturColors {
		return true, fmt.Sprintf(" — exact: improved by %d deploy(s)", dsaturColors-exactColors)
	}
	return false, " — exact: confirmed optimal"
}

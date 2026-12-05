package service

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

// Transcribed from test/unit/service/mutationGrouper.test.ts and
// test/unit/service/exactColoring.test.ts.

// fakeToken is a token with fixed positions.  Only the methods defined
// below can be called; the embedded interface is nil.
type fakeToken struct {
	antlr.Token
	line   int
	column int
	start  int
	stop   int
	index  int
	text   string
}

func (f *fakeToken) GetLine() int       { return f.line }
func (f *fakeToken) GetColumn() int     { return f.column }
func (f *fakeToken) GetStart() int      { return f.start }
func (f *fakeToken) GetStop() int       { return f.stop }
func (f *fakeToken) GetTokenIndex() int { return f.index }
func (f *fakeToken) GetText() string    { return f.text }

// mutationAt returns a mutation that starts on the given line.  The
// grouping reads only the line of the first token.
func mutationAt(line int, name ...string) *mutator.Mutation {
	mutationName := fmt.Sprintf("m@%d", line)
	if len(name) > 0 {
		mutationName = name[0]
	}
	return &mutator.Mutation{
		Name:        mutationName,
		Replacement: "X",
		Start:       &fakeToken{line: line},
		End:         &fakeToken{line: line},
		Text:        "orig",
	}
}

type lineCoverage struct {
	line  int
	tests []string
}

func coverageOf(entries ...lineCoverage) *LineTests {
	perLine := NewLineTests()
	for _, entry := range entries {
		perLine.Set(entry.line, NewTestSet(entry.tests...))
	}
	return perLine
}

func everyMutationAppearsExactlyOnce(groups []MutationGroup, mutations []*mutator.Mutation) bool {
	seen := map[*mutator.Mutation]int{}
	total := 0
	for _, group := range groups {
		for _, mutation := range group.Mutations {
			seen[mutation]++
			total++
		}
	}
	if total != len(mutations) || len(seen) != len(mutations) {
		return false
	}
	for _, mutation := range mutations {
		if seen[mutation] != 1 {
			return false
		}
	}
	return true
}

func noGroupHasInternalConflict(groups []MutationGroup, testMethodsPerLine *LineTests) bool {
	for _, group := range groups {
		seen := map[string]bool{}
		for _, mutation := range group.Mutations {
			for _, id := range testMethodsPerLine.Get(mutation.Start.GetLine()).IDs() {
				if seen[id] {
					return false
				}
				seen[id] = true
			}
		}
	}
	return true
}

func groupOf(result Grouping, mutation *mutator.Mutation) int {
	for index, group := range result.Groups {
		for _, member := range group.Mutations {
			if member == mutation {
				return index
			}
		}
	}
	return -1
}

func distinctInts(values []int) int {
	set := map[int]bool{}
	for _, value := range values {
		set[value] = true
	}
	return len(set)
}

func sameMutations(a, b []*mutator.Mutation) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func TestGroupMutations(t *testing.T) {
	t.Run("no mutations give no groups and lower bound 0", func(t *testing.T) {
		result := GroupMutations(nil, coverageOf())

		if len(result.Groups) != 0 {
			t.Errorf("groups = %d, want 0", len(result.Groups))
		}
		if result.LowerBound != 0 {
			t.Errorf("lower bound = %d, want 0", result.LowerBound)
		}
	})

	t.Run("a single mutation gives one group of size 1", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1)}
		testMethodsPerLine := coverageOf(lineCoverage{1, []string{"t1"}})

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 1 {
			t.Fatalf("groups = %d, want 1", len(result.Groups))
		}
		if !sameMutations(result.Groups[0].Mutations, mutations) {
			t.Errorf("mutations of group 0 = %v, want the input", result.Groups[0].Mutations)
		}
		if got := result.Groups[0].TestMethods.IDs(); !reflect.DeepEqual(got, []string{"t1"}) {
			t.Errorf("tests of group 0 = %v, want [t1]", got)
		}
		if result.LowerBound != 1 {
			t.Errorf("lower bound = %d, want 1", result.LowerBound)
		}
	})

	t.Run("two mutations with disjoint tests are merged into one group", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1), mutationAt(2)}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t1"}},
			lineCoverage{2, []string{"t2"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 1 {
			t.Fatalf("groups = %d, want 1", len(result.Groups))
		}
		if got := result.Groups[0].TestMethods.IDs(); !reflect.DeepEqual(got, []string{"t1", "t2"}) {
			t.Errorf("tests of group 0 = %v, want [t1 t2]", got)
		}
		if result.LowerBound != 1 {
			t.Errorf("lower bound = %d, want 1", result.LowerBound)
		}
	})

	t.Run("two mutations sharing a test are in different groups", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1), mutationAt(2)}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"shared"}},
			lineCoverage{2, []string{"shared"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 2 {
			t.Errorf("groups = %d, want 2", len(result.Groups))
		}
		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
	})

	t.Run("a triangle of conflicts gives three groups numbered 0, 1 and 2", func(t *testing.T) {
		m0, m1, m2 := mutationAt(1), mutationAt(2), mutationAt(3)
		mutations := []*mutator.Mutation{m0, m1, m2}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t12", "t13"}},
			lineCoverage{2, []string{"t12", "t23"}},
			lineCoverage{3, []string{"t13", "t23"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 3 {
			t.Errorf("groups = %d, want 3", len(result.Groups))
		}
		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
		indices := map[int]bool{groupOf(result, m0): true, groupOf(result, m1): true, groupOf(result, m2): true}
		if !reflect.DeepEqual(indices, map[int]bool{0: true, 1: true, 2: true}) {
			t.Errorf("group indices = %v, want 0, 1 and 2", indices)
		}
	})

	t.Run("fully disjoint coverage gives a single group", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1), mutationAt(2), mutationAt(3), mutationAt(4)}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"ta"}},
			lineCoverage{2, []string{"tb"}},
			lineCoverage{3, []string{"tc"}},
			lineCoverage{4, []string{"td"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 1 {
			t.Errorf("groups = %d, want 1", len(result.Groups))
		}
		if result.LowerBound != 1 {
			t.Errorf("lower bound = %d, want 1", result.LowerBound)
		}
	})

	t.Run("one mutation conflicting with four mutually disjoint ones gives 2 groups", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1, "hub"), mutationAt(2), mutationAt(3), mutationAt(4), mutationAt(5)}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t12", "t13", "t14", "t15"}},
			lineCoverage{2, []string{"t12", "t2"}},
			lineCoverage{3, []string{"t13", "t3"}},
			lineCoverage{4, []string{"t14", "t4"}},
			lineCoverage{5, []string{"t15", "t5"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 2 {
			t.Errorf("groups = %d, want 2", len(result.Groups))
		}
		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
		if !noGroupHasInternalConflict(result.Groups, testMethodsPerLine) {
			t.Error("a group holds two mutations covered by the same test")
		}
	})

	t.Run("a complete bipartite graph K(3,3) gives 2 groups of 3", func(t *testing.T) {
		mutations := []*mutator.Mutation{
			mutationAt(1, "a1"), mutationAt(2, "a2"), mutationAt(3, "a3"),
			mutationAt(4, "b1"), mutationAt(5, "b2"), mutationAt(6, "b3"),
		}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"ta1", "x14", "x15", "x16"}},
			lineCoverage{2, []string{"ta2", "x24", "x25", "x26"}},
			lineCoverage{3, []string{"ta3", "x34", "x35", "x36"}},
			lineCoverage{4, []string{"tb1", "x14", "x24", "x34"}},
			lineCoverage{5, []string{"tb2", "x15", "x25", "x35"}},
			lineCoverage{6, []string{"tb3", "x16", "x26", "x36"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 2 {
			t.Fatalf("groups = %d, want 2", len(result.Groups))
		}
		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
		for index, group := range result.Groups {
			if len(group.Mutations) != 3 {
				t.Errorf("group %d has %d mutations, want 3", index, len(group.Mutations))
			}
		}
		if !noGroupHasInternalConflict(result.Groups, testMethodsPerLine) {
			t.Error("a group holds two mutations covered by the same test")
		}
		if !everyMutationAppearsExactlyOnce(result.Groups, mutations) {
			t.Error("the groups are not a partition of the mutations")
		}
	})

	t.Run("a mix of shared and separate tests gives a partition without conflicts", func(t *testing.T) {
		mutations := []*mutator.Mutation{
			mutationAt(10, "a"), mutationAt(20, "b"), mutationAt(30, "c"), mutationAt(40, "d"), mutationAt(50, "e"),
		}
		testMethodsPerLine := coverageOf(
			lineCoverage{10, []string{"t1", "t2"}},
			lineCoverage{20, []string{"t3"}},
			lineCoverage{30, []string{"t2", "t4"}},
			lineCoverage{40, []string{"t5"}},
			lineCoverage{50, []string{"t1", "t5"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if !everyMutationAppearsExactlyOnce(result.Groups, mutations) {
			t.Error("the groups are not a partition of the mutations")
		}
		if !noGroupHasInternalConflict(result.Groups, testMethodsPerLine) {
			t.Error("a group holds two mutations covered by the same test")
		}
		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
	})

	t.Run("mutations without covering tests are merged into one group", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1), mutationAt(2), mutationAt(3)}

		result := GroupMutations(mutations, coverageOf())

		if len(result.Groups) != 1 {
			t.Fatalf("groups = %d, want 1", len(result.Groups))
		}
		if len(result.Groups[0].Mutations) != 3 {
			t.Errorf("group 0 has %d mutations, want 3", len(result.Groups[0].Mutations))
		}
		if result.LowerBound != 0 {
			t.Errorf("lower bound = %d, want 0", result.LowerBound)
		}
	})

	t.Run("one test covering every mutation puts each mutation in its own group", func(t *testing.T) {
		mutations := []*mutator.Mutation{
			mutationAt(1, "m0"), mutationAt(2, "m1"), mutationAt(3, "m2"), mutationAt(4, "m3"), mutationAt(5, "m4"),
		}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t"}},
			lineCoverage{2, []string{"t"}},
			lineCoverage{3, []string{"t"}},
			lineCoverage{4, []string{"t"}},
			lineCoverage{5, []string{"t"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 5 {
			t.Errorf("groups = %d, want 5", len(result.Groups))
		}
		if result.LowerBound != 5 {
			t.Errorf("lower bound = %d, want 5", result.LowerBound)
		}
		var indices []int
		for _, mutation := range mutations {
			indices = append(indices, groupOf(result, mutation))
		}
		if distinctInts(indices) != 5 {
			t.Errorf("group indices = %v, want 5 distinct", indices)
		}
	})

	t.Run("the lower bound is the size of the larger of two sets sharing a test", func(t *testing.T) {
		mutations := []*mutator.Mutation{
			mutationAt(1), mutationAt(2), mutationAt(3), mutationAt(4),
			mutationAt(5), mutationAt(6), mutationAt(7), mutationAt(8),
		}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"tSmall"}},
			lineCoverage{2, []string{"tSmall"}},
			lineCoverage{3, []string{"tSmall"}},
			lineCoverage{4, []string{"tBig"}},
			lineCoverage{5, []string{"tBig"}},
			lineCoverage{6, []string{"tBig"}},
			lineCoverage{7, []string{"tBig"}},
			lineCoverage{8, []string{"tBig"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if result.LowerBound != 5 {
			t.Errorf("lower bound = %d, want 5", result.LowerBound)
		}
		if len(result.Groups) != 5 {
			t.Errorf("groups = %d, want 5", len(result.Groups))
		}
	})

	t.Run("two lines with the same TestSet value give two entries in the witness", func(t *testing.T) {
		sharedSet := NewTestSet("t")
		testMethodsPerLine := NewLineTests()
		testMethodsPerLine.Set(1, sharedSet)
		testMethodsPerLine.Set(2, sharedSet)
		mutations := []*mutator.Mutation{mutationAt(1, "m0"), mutationAt(2, "m1")}

		result := GroupMutations(mutations, testMethodsPerLine)

		if result.LowerBound != 2 {
			t.Errorf("lower bound = %d, want 2", result.LowerBound)
		}
		if len(result.Groups) != 2 {
			t.Errorf("groups = %d, want 2", len(result.Groups))
		}
		if groupOf(result, mutations[0]) == groupOf(result, mutations[1]) {
			t.Error("both mutations are in the same group")
		}
	})

	t.Run("of two uncolored mutations with equal saturation and degree the lower index is colored first", func(t *testing.T) {
		m0, m1, m2, m3 := mutationAt(1), mutationAt(2), mutationAt(3), mutationAt(4)
		mutations := []*mutator.Mutation{m0, m1, m2, m3}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t01"}},
			lineCoverage{2, []string{"t01"}},
			lineCoverage{3, []string{"t23"}},
			lineCoverage{4, []string{"t23"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 2 {
			t.Errorf("groups = %d, want 2", len(result.Groups))
		}
		if groupOf(result, m0) != groupOf(result, m2) {
			t.Error("m0 and m2 are in different groups")
		}
		if groupOf(result, m1) != groupOf(result, m3) {
			t.Error("m1 and m3 are in different groups")
		}
		if groupOf(result, m0) == groupOf(result, m1) {
			t.Error("m0 and m1 are in the same group")
		}
	})

	t.Run("methods of the same name on different test classes do not conflict", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1), mutationAt(2)}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"FooTest.a"}},
			lineCoverage{2, []string{"BarTest.a"}},
		)

		result := GroupMutations(mutations, testMethodsPerLine)

		if len(result.Groups) != 1 {
			t.Fatalf("groups = %d, want 1", len(result.Groups))
		}
		if got := result.Groups[0].TestMethods.IDs(); !reflect.DeepEqual(got, []string{"FooTest.a", "BarTest.a"}) {
			t.Errorf("tests of group 0 = %v, want [FooTest.a BarTest.a]", got)
		}
	})

	t.Run("the same input gives the same result twice", func(t *testing.T) {
		mutations := []*mutator.Mutation{mutationAt(1, "a"), mutationAt(2, "b"), mutationAt(3, "c"), mutationAt(4, "d")}
		testMethodsPerLine := coverageOf(
			lineCoverage{1, []string{"t1", "t2"}},
			lineCoverage{2, []string{"t2"}},
			lineCoverage{3, []string{"t3"}},
			lineCoverage{4, []string{"t1", "t3"}},
		)

		a := GroupMutations(mutations, testMethodsPerLine)
		b := GroupMutations(mutations, testMethodsPerLine)

		if len(b.Groups) != len(a.Groups) {
			t.Fatalf("groups = %d and %d", len(a.Groups), len(b.Groups))
		}
		if b.LowerBound != a.LowerBound {
			t.Errorf("lower bounds = %d and %d", a.LowerBound, b.LowerBound)
		}
		for index, group := range a.Groups {
			if !sameMutations(b.Groups[index].Mutations, group.Mutations) {
				t.Errorf("mutations of group %d differ", index)
			}
			if !reflect.DeepEqual(b.Groups[index].TestMethods.IDs(), group.TestMethods.IDs()) {
				t.Errorf("tests of group %d differ: %v and %v", index, group.TestMethods.IDs(), b.Groups[index].TestMethods.IDs())
			}
		}
	})
}

// Each case is an input for which removing one part of the order
// "saturation, then degree, then lowest index" changes the coloring.
func TestGroupMutationsColoringIsDeterministic(t *testing.T) {
	colorMutations := func(testsPerMutation [][]string) Grouping {
		var mutations []*mutator.Mutation
		var entries []lineCoverage
		for index, tests := range testsPerMutation {
			mutations = append(mutations, mutationAt(index+1))
			entries = append(entries, lineCoverage{index + 1, tests})
		}
		return GroupMutations(mutations, coverageOf(entries...))
	}

	cases := []struct {
		name             string
		testsPerMutation [][]string
		coloring         []int
		lowerBound       int
		groups           int
	}{
		{
			name: "saturation and degree both decide the order",
			testsPerMutation: [][]string{
				{"T0", "T3"}, {"T0"}, {"T3"}, {"T2"}, {"T1", "T3"}, {"T1", "T2"}, {"T0"},
			},
			coloring:   []int{0, 1, 2, 1, 1, 0, 2},
			lowerBound: 3,
			groups:     3,
		},
		{
			name: "of two tests covering the same largest number of mutations the first gives the witness",
			testsPerMutation: [][]string{
				{"T0", "T1"}, {"T2", "T3"}, {"T0", "T1", "T2"}, {"T0", "T1", "T2", "T3"}, {"T0", "T3"}, {"T3"},
			},
			coloring:   []int{0, 0, 1, 2, 3, 1},
			lowerBound: 4,
			groups:     4,
		},
		{
			name: "degree decides only between equal saturations",
			testsPerMutation: [][]string{
				{"T0", "T2"}, {"T1"}, {"T2"}, {"T0", "T2"}, {"T0"}, {"T1"}, {"T1"}, {"T1"}, {"T1", "T2"}, {"T0", "T2"},
			},
			coloring:   []int{0, 0, 1, 2, 1, 1, 2, 4, 3, 4},
			lowerBound: 5,
			groups:     5,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result := colorMutations(c.testsPerMutation)

			if !reflect.DeepEqual(result.Coloring, c.coloring) {
				t.Errorf("coloring = %v, want %v", result.Coloring, c.coloring)
			}
			if result.LowerBound != c.lowerBound {
				t.Errorf("lower bound = %d, want %d", result.LowerBound, c.lowerBound)
			}
			if len(result.Groups) != c.groups {
				t.Errorf("groups = %d, want %d", len(result.Groups), c.groups)
			}
		})
	}

	t.Run("no mutations give empty groups, adjacency, witness, coloring and tests", func(t *testing.T) {
		result := GroupMutations(nil, NewLineTests())

		if len(result.Groups) != 0 || result.LowerBound != 0 {
			t.Errorf("groups = %d, lower bound = %d, want 0 and 0", len(result.Groups), result.LowerBound)
		}
		if len(result.Adjacency) != 0 || len(result.Witness) != 0 || len(result.Coloring) != 0 || len(result.Tests) != 0 {
			t.Errorf("adjacency = %v, witness = %v, coloring = %v, tests = %v, want all empty", result.Adjacency, result.Witness, result.Coloring, result.Tests)
		}
	})
}

func TestAssembleGroups(t *testing.T) {
	m0, m1, m2 := mutationAt(1), mutationAt(2), mutationAt(3)
	tests := []*TestSet{NewTestSet("a", "b"), NewTestSet("c"), NewTestSet("b", "d")}

	groups := AssembleGroups([]*mutator.Mutation{m0, m1, m2}, tests, []int{1, 0, 1})

	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	if !sameMutations(groups[0].Mutations, []*mutator.Mutation{m1}) {
		t.Errorf("group 0 does not hold exactly the mutation of color 0")
	}
	if !sameMutations(groups[1].Mutations, []*mutator.Mutation{m0, m2}) {
		t.Errorf("group 1 does not hold the mutations of color 1 in input order")
	}
	if got := groups[0].TestMethods.IDs(); !reflect.DeepEqual(got, []string{"c"}) {
		t.Errorf("tests of group 0 = %v, want [c]", got)
	}
	if got := groups[1].TestMethods.IDs(); !reflect.DeepEqual(got, []string{"a", "b", "d"}) {
		t.Errorf("tests of group 1 = %v, want [a b d]", got)
	}
}

// mycielskiM4Vertices is the number of vertices of the Mycielski graph
// M4: 11 vertices, 20 edges, no triangle, and no coloring with fewer than
// 4 colors.  Vertices 0 to 4 form a cycle, vertex 5+i is adjacent to the
// two neighbors of vertex i in the cycle, and vertex 10 is adjacent to
// vertices 5 to 9.
const mycielskiM4Vertices = 11

func buildMycielskiAdjacency() [][]int {
	edges := [][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 0},
		{5, 1}, {5, 4},
		{6, 0}, {6, 2},
		{7, 1}, {7, 3},
		{8, 2}, {8, 4},
		{9, 3}, {9, 0},
		{10, 5}, {10, 6}, {10, 7}, {10, 8}, {10, 9},
	}
	adjacency := make([][]int, mycielskiM4Vertices)
	for index := range adjacency {
		adjacency[index] = []int{}
	}
	for _, edge := range edges {
		adjacency[edge[0]] = append(adjacency[edge[0]], edge[1])
		adjacency[edge[1]] = append(adjacency[edge[1]], edge[0])
	}
	return adjacency
}

func isValidColoring(coloring []int, adjacency [][]int) bool {
	if len(coloring) != len(adjacency) {
		return false
	}
	for vertex, neighbors := range adjacency {
		if coloring[vertex] < 0 {
			return false
		}
		for _, neighbor := range neighbors {
			if coloring[vertex] == coloring[neighbor] {
				return false
			}
		}
	}
	return true
}

func TestBuildAdjacency(t *testing.T) {
	t.Run("disjoint test sets give no edges", func(t *testing.T) {
		adjacency := BuildAdjacency([]*TestSet{NewTestSet("a"), NewTestSet("b"), NewTestSet("c")})

		if !reflect.DeepEqual(adjacency, [][]int{{}, {}, {}}) {
			t.Errorf("adjacency = %v, want three empty lists", adjacency)
		}
	})

	t.Run("test sets that all share one test give a complete graph", func(t *testing.T) {
		adjacency := BuildAdjacency([]*TestSet{
			NewTestSet("shared", "a"),
			NewTestSet("shared", "b"),
			NewTestSet("shared", "c"),
		})

		if !reflect.DeepEqual(adjacency, [][]int{{1, 2}, {0, 2}, {0, 1}}) {
			t.Errorf("adjacency = %v, want [[1 2] [0 2] [0 1]]", adjacency)
		}
	})

	t.Run("a small and a large set sharing one test are adjacent in both input orders", func(t *testing.T) {
		big := NewTestSet("x", "y", "z", "shared")
		small := NewTestSet("shared")

		first := BuildAdjacency([]*TestSet{small, big})
		reverse := BuildAdjacency([]*TestSet{big, small})

		want := [][]int{{1}, {0}}
		if !reflect.DeepEqual(first, want) {
			t.Errorf("adjacency of (small, big) = %v, want %v", first, want)
		}
		if !reflect.DeepEqual(reverse, want) {
			t.Errorf("adjacency of (big, small) = %v, want %v", reverse, want)
		}
	})
}

func TestTryKColoring(t *testing.T) {
	triangle := [][]int{{1, 2}, {0, 2}, {0, 1}}
	k4 := [][]int{{1, 2, 3}, {0, 2, 3}, {0, 1, 3}, {0, 1, 2}}
	c5 := [][]int{{1, 4}, {0, 2}, {1, 3}, {2, 4}, {0, 3}}

	t.Run("k below the witness size gives nil", func(t *testing.T) {
		if result := TryKColoring([][]int{{1}, {0}}, 2, 1, []int{0, 1}); result != nil {
			t.Errorf("coloring = %v, want nil", result)
		}
	})

	t.Run("an empty graph with k=1 gives the empty coloring", func(t *testing.T) {
		result := TryKColoring([][]int{}, 0, 1, nil)

		if result == nil || len(result) != 0 {
			t.Errorf("coloring = %#v, want an empty coloring that is not nil", result)
		}
	})

	t.Run("a triangle has no 2-coloring", func(t *testing.T) {
		if result := TryKColoring(triangle, 3, 2, nil); result != nil {
			t.Errorf("coloring = %v, want nil", result)
		}
	})

	t.Run("a triangle has a 3-coloring", func(t *testing.T) {
		result := TryKColoring(triangle, 3, 3, nil)

		if !isValidColoring(result, triangle) {
			t.Fatalf("coloring = %v is not valid", result)
		}
		if distinctInts(result) != 3 {
			t.Errorf("coloring = %v, want 3 colors", result)
		}
	})

	t.Run("K4 has a 4-coloring and no 3-coloring", func(t *testing.T) {
		if result := TryKColoring(k4, 4, 4, nil); result == nil {
			t.Error("no coloring with k=4")
		}
		if result := TryKColoring(k4, 4, 3, nil); result != nil {
			t.Errorf("coloring with k=3 = %v, want nil", result)
		}
	})

	t.Run("a cycle of 5 has a 3-coloring and no 2-coloring", func(t *testing.T) {
		result := TryKColoring(c5, 5, 3, nil)
		fail := TryKColoring(c5, 5, 2, nil)

		if !isValidColoring(result, c5) {
			t.Errorf("coloring with k=3 = %v is not valid", result)
		}
		if fail != nil {
			t.Errorf("coloring with k=2 = %v, want nil", fail)
		}
	})

	t.Run("the witness vertices keep the colors 0, 1 and 2", func(t *testing.T) {
		result := TryKColoring(triangle, 3, 3, []int{0, 1, 2})

		if !reflect.DeepEqual(result, []int{0, 1, 2}) {
			t.Errorf("coloring = %v, want [0 1 2]", result)
		}
	})

	t.Run("Mycielski M4 has a 4-coloring", func(t *testing.T) {
		adjacency := buildMycielskiAdjacency()

		result := TryKColoring(adjacency, mycielskiM4Vertices, 4, nil)

		if !isValidColoring(result, adjacency) {
			t.Fatalf("coloring = %v is not valid", result)
		}
		if distinctInts(result) > 4 {
			t.Errorf("coloring = %v, want at most 4 colors", result)
		}
	})

	t.Run("Mycielski M4 has no 3-coloring", func(t *testing.T) {
		adjacency := buildMycielskiAdjacency()

		if result := TryKColoring(adjacency, mycielskiM4Vertices, 3, nil); result != nil {
			t.Errorf("coloring = %v, want nil", result)
		}
	})

	t.Run("a triangle with k=2 and a witness that takes both colors gives nil", func(t *testing.T) {
		if result := TryKColoring(triangle, 3, 2, []int{0, 1}); result != nil {
			t.Errorf("coloring = %v, want nil", result)
		}
	})

	t.Run("a vertex adjacent to three vertices that are not adjacent to each other has a 2-coloring", func(t *testing.T) {
		adjacency := [][]int{{1, 2, 3}, {0}, {0}, {0}}

		result := TryKColoring(adjacency, 4, 2, nil)

		if !isValidColoring(result, adjacency) {
			t.Fatalf("coloring = %v is not valid", result)
		}
		if distinctInts(result) != 2 {
			t.Errorf("coloring = %v, want 2 colors", result)
		}
	})
}

// The order in which vertices are colored is highest saturation, then
// highest degree, then lowest index.  These cases assert the exact
// coloring, which a different order changes.
func TestTryKColoringSelectionIsDeterministic(t *testing.T) {
	cases := []struct {
		name      string
		adjacency [][]int
		k         int
		witness   []int
		want      []int
	}{
		{
			name:      "in a path of 4 the two middle vertices are colored before the ends",
			adjacency: [][]int{{1}, {0, 2}, {1, 3}, {2}},
			k:         2,
			want:      []int{1, 0, 1, 0},
		},
		{
			name:      "in a triangle with one extra vertex on two of its vertices saturation is compared before degree",
			adjacency: [][]int{{1, 2}, {0, 2, 3}, {0, 1, 4}, {1}, {2}},
			k:         3,
			want:      []int{2, 0, 1, 1, 0},
		},
		{
			name:      "in a cycle of 5 the third color is given to the last vertex",
			adjacency: [][]int{{1, 4}, {0, 2}, {1, 3}, {2, 4}, {3, 0}},
			k:         3,
			want:      []int{0, 1, 0, 1, 2},
		},
		{
			name:      "a later vertex with higher saturation is colored before an earlier vertex with higher degree",
			adjacency: [][]int{{1, 2, 3}, {0, 3, 5}, {0, 3}, {0, 1, 2}, {5}, {1, 4}},
			k:         4,
			witness:   []int{0},
			want:      []int{0, 1, 1, 2, 1, 0},
		},
		{
			name:      "degree decides only between equal saturations",
			adjacency: [][]int{{2, 5}, {3, 4}, {0, 3}, {1, 2, 6}, {1, 6}, {0}, {3, 4}},
			k:         3,
			witness:   []int{5},
			want:      []int{1, 0, 0, 1, 1, 0, 0},
		},
		{
			name:      "uncolored neighbors are not counted as used colors",
			adjacency: [][]int{{4}, {}, {3, 5}, {2, 4}, {0, 3}, {2}},
			k:         2,
			want:      []int{1, 0, 0, 1, 0, 1},
		},
		{
			name: "after a color fails deeper in the search the next color is tried",
			adjacency: [][]int{
				{3, 6, 8, 9},
				{2, 3, 5, 8},
				{1, 3, 6, 7, 8},
				{0, 1, 2, 4, 6, 9},
				{3, 5, 6},
				{1, 4, 6, 7, 8, 9},
				{0, 2, 3, 4, 5, 7, 8, 9},
				{2, 5, 6, 9},
				{0, 1, 2, 5, 6},
				{0, 3, 5, 6, 7},
			},
			k:       4,
			witness: []int{9},
			want:    []int{3, 1, 0, 2, 0, 3, 1, 2, 2, 0},
		},
		{
			name:      "witness vertices are colored by their position in the witness",
			adjacency: [][]int{{1, 2}, {0, 2}, {0, 1}},
			k:         3,
			witness:   []int{2, 0},
			want:      []int{1, 2, 0},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result := TryKColoring(c.adjacency, len(c.adjacency), c.k, c.witness)

			if !reflect.DeepEqual(result, c.want) {
				t.Errorf("coloring = %v, want %v", result, c.want)
			}
			if !isValidColoring(result, c.adjacency) {
				t.Errorf("coloring = %v is not valid", result)
			}
		})
	}
}

func TestSolveColoring(t *testing.T) {
	triangle := [][]int{{1, 2}, {0, 2}, {0, 1}}
	baseInput := func() SolveColoringInput {
		return SolveColoringInput{
			Adjacency:      [][]int{{}},
			N:              1,
			LowerBound:     1,
			DsaturColors:   1,
			Witness:        nil,
			DsaturColoring: []int{0},
		}
	}

	t.Run("heuristic colors equal to the lower bound return the heuristic coloring as optimal", func(t *testing.T) {
		result, err := SolveColoring(baseInput())

		if err != nil {
			t.Fatal(err)
		}
		if !result.Optimal {
			t.Error("optimal = false, want true")
		}
		if !reflect.DeepEqual(result.Coloring, []int{0}) {
			t.Errorf("coloring = %v, want [0]", result.Coloring)
		}
		if result.LowerBound != 1 {
			t.Errorf("lower bound = %d, want 1", result.LowerBound)
		}
	})

	t.Run("a triangle needs 3 colors", func(t *testing.T) {
		result, err := SolveColoring(SolveColoringInput{
			Adjacency:      triangle,
			N:              3,
			LowerBound:     2,
			DsaturColors:   3,
			DsaturColoring: []int{0, 1, 2},
		})

		if err != nil {
			t.Fatal(err)
		}
		if !result.Optimal {
			t.Error("optimal = false, want true")
		}
		if result.LowerBound != 3 {
			t.Errorf("lower bound = %d, want 3", result.LowerBound)
		}
		if !isValidColoring(result.Coloring, triangle) {
			t.Errorf("coloring = %v is not valid", result.Coloring)
		}
		if distinctInts(result.Coloring) != 3 {
			t.Errorf("coloring = %v, want 3 colors", result.Coloring)
		}
	})

	t.Run("a heuristic count of 4 for a triangle is lowered to 3", func(t *testing.T) {
		result, err := SolveColoring(SolveColoringInput{
			Adjacency:      triangle,
			N:              3,
			LowerBound:     2,
			DsaturColors:   4,
			DsaturColoring: []int{0, 1, 2},
		})

		if err != nil {
			t.Fatal(err)
		}
		if distinctInts(result.Coloring) != 3 {
			t.Errorf("coloring = %v, want 3 colors", result.Coloring)
		}
		if !result.Optimal {
			t.Error("optimal = false, want true")
		}
	})

	t.Run("Mycielski M4 with a heuristic count of 5 needs 4 colors", func(t *testing.T) {
		adjacency := buildMycielskiAdjacency()

		result, err := SolveColoring(SolveColoringInput{
			Adjacency:      adjacency,
			N:              mycielskiM4Vertices,
			LowerBound:     2,
			DsaturColors:   5,
			DsaturColoring: []int{0, 1, 0, 1, 0, 2, 3, 2, 3, 2, 4},
		})

		if err != nil {
			t.Fatal(err)
		}
		if !result.Optimal {
			t.Error("optimal = false, want true")
		}
		if result.LowerBound != 4 {
			t.Errorf("lower bound = %d, want 4", result.LowerBound)
		}
		if distinctInts(result.Coloring) > 4 {
			t.Errorf("coloring = %v, want at most 4 colors", result.Coloring)
		}
		if !isValidColoring(result.Coloring, adjacency) {
			t.Errorf("coloring = %v is not valid", result.Coloring)
		}
	})

	t.Run("a lower bound below the witness size is an error", func(t *testing.T) {
		input := baseInput()
		input.Witness = []int{0, 1}
		input.LowerBound = 1

		_, err := SolveColoring(input)

		if err == nil {
			t.Fatal("no error")
		}
		if want := "solveColoring: lowerBound=1 is below witness size 2"; err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})

	// With a lower bound of 2 and 5 heuristic colors the first k tried is
	// 3, the midpoint rounded down.  M4 has no 3-coloring, so the lower
	// bound becomes 4.  Rounding up would try 4 first, find a coloring and
	// leave the lower bound below 4.
	t.Run("the midpoint of an odd sum is rounded down", func(t *testing.T) {
		result, err := SolveColoring(SolveColoringInput{
			Adjacency:      buildMycielskiAdjacency(),
			N:              mycielskiM4Vertices,
			LowerBound:     2,
			DsaturColors:   5,
			DsaturColoring: []int{0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0},
		})

		if err != nil {
			t.Fatal(err)
		}
		if result.LowerBound != 4 {
			t.Errorf("lower bound = %d, want 4", result.LowerBound)
		}
		if !result.Optimal {
			t.Error("optimal = false, want true")
		}
	})

	t.Run("a lower bound above the heuristic colors is reported as not optimal", func(t *testing.T) {
		input := baseInput()
		input.LowerBound = 5
		input.DsaturColors = 3

		result, err := SolveColoring(input)

		if err != nil {
			t.Fatal(err)
		}
		if result.Optimal {
			t.Error("optimal = true, want false")
		}
		if result.LowerBound != 5 {
			t.Errorf("lower bound = %d, want 5", result.LowerBound)
		}
	})

	t.Run("the returned coloring is a copy of the heuristic coloring", func(t *testing.T) {
		input := baseInput()
		dsaturColoring := []int{0}
		input.DsaturColoring = dsaturColoring

		result, err := SolveColoring(input)

		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.Coloring, []int{0}) {
			t.Fatalf("coloring = %v, want [0]", result.Coloring)
		}
		dsaturColoring[0] = 7
		if result.Coloring[0] != 0 {
			t.Error("changing the input coloring changed the result")
		}
	})
}

func TestDecideExactOutcome(t *testing.T) {
	t.Run("fewer colors than the heuristic selects the exact coloring", func(t *testing.T) {
		useExact, suffix := DecideExactOutcome(SolveColoringResult{Coloring: []int{2, 0, 1}, LowerBound: 2, Optimal: true}, 4)

		if !useExact {
			t.Error("useExact = false, want true")
		}
		if want := " — exact: improved by 1 deploy(s)"; suffix != want {
			t.Errorf("suffix = %q, want %q", suffix, want)
		}
	})

	t.Run("the same number of colors as the heuristic keeps the heuristic coloring", func(t *testing.T) {
		useExact, suffix := DecideExactOutcome(SolveColoringResult{Coloring: []int{0, 1}, LowerBound: 2, Optimal: true}, 2)

		if useExact {
			t.Error("useExact = true, want false")
		}
		if want := " — exact: confirmed optimal"; suffix != want {
			t.Errorf("suffix = %q, want %q", suffix, want)
		}
	})
}

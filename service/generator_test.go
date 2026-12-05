package service

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

// Transcribed from test/unit/service/mutantGenerator.test.ts and
// test/unit/service/mutationLocation.test.ts.
//
// Upstream's mutationLocation cases build tokens as plain objects.  The
// cases here take tokens from mutator.Parse, and use fakeToken for the
// token shapes the lexer does not produce: a token whose text contains a
// line break and a token with empty text.  Upstream's cases for an
// undefined startIndex, stopIndex or token text correspond to a nil token;
// a Go token always has offsets and a text.

const (
	incrementClass  = "public class Test { public static void method() { integer i = 0; ++i; } }"
	boundaryClass   = "public class Test { public static boolean method() { return 5 < 10; } }"
	arithmeticClass = "public class Test { public static Integer method() { return 1 + 2; } }"
	twoMethodsClass = "public class Test {\n" +
		"  public static integer m1() { integer i = 0; ++i; return i; }\n" +
		"  public static integer m2() { integer j = 0; ++j; return j; }\n" +
		"}"
)

var allMutatorNames = []string{
	"ArgumentPropagation",
	"ArithmeticOperator",
	"ArithmeticOperatorDeletion",
	"BitwiseOperator",
	"BoundaryCondition",
	"ConstructorCall",
	"EmptyReturn",
	"EqualityCondition",
	"ExperimentalSwitch",
	"FalseReturn",
	"Increment",
	"InlineConstant",
	"InvertNegatives",
	"LogicalOperator",
	"LogicalOperatorDeletion",
	"MemberVariable",
	"NakedReceiver",
	"Negation",
	"NonVoidMethodCall",
	"NullReturn",
	"RemoveConditionals",
	"RemoveIncrements",
	"Switch",
	"TrueReturn",
	"UnaryOperatorInsertion",
	"VoidMethodCall",
}

func lineSet(lines ...int) map[int]bool {
	set := map[int]bool{}
	for _, line := range lines {
		set[line] = true
	}
	return set
}

// computeWith returns the mutations of source on the covered lines, and
// the warnings the generator gave.
func computeWith(t *testing.T, source string, covered map[int]bool, filter *MutatorFilter) (mutations []*mutator.Mutation, parsed *mutator.Parsed, warnings []string) {
	t.Helper()
	generator := &MutantGenerator{Warn: func(message string) { warnings = append(warnings, message) }}
	mutations, parsed, err := generator.Compute(source, covered, nil, filter, nil, nil, nil)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	return mutations, parsed, warnings
}

func mutationsNamed(mutations []*mutator.Mutation, name string) []*mutator.Mutation {
	var named []*mutator.Mutation
	for _, mutation := range mutations {
		if mutation.Name == name {
			named = append(named, mutation)
		}
	}
	return named
}

func hasMutation(mutations []*mutator.Mutation, name, replacement string) bool {
	for _, mutation := range mutations {
		if mutation.Name == name && mutation.Replacement == replacement {
			return true
		}
	}
	return false
}

func assertAllNamed(t *testing.T, mutations []*mutator.Mutation, name string) {
	t.Helper()
	for _, mutation := range mutations {
		if mutation.Name != name {
			t.Errorf("mutation of %s, want only %s", mutation.Name, name)
		}
	}
}

func assertNoneNamed(t *testing.T, mutations []*mutator.Mutation, name string) {
	t.Helper()
	if found := mutationsNamed(mutations, name); len(found) != 0 {
		t.Errorf("%d mutations of %s, want 0", len(found), name)
	}
}

func TestMutantGeneratorCompute(t *testing.T) {
	t.Run("an increment on a covered line gives a mutation to a decrement", func(t *testing.T) {
		result, _, _ := computeWith(t, incrementClass, lineSet(1), nil)

		increments := mutationsNamed(result, "IncrementMutator")
		if len(increments) != 1 {
			t.Fatalf("%d increment mutations, want 1", len(increments))
		}
		if increments[0].Replacement != "--" {
			t.Errorf("replacement = %q, want %q", increments[0].Replacement, "--")
		}
	})

	t.Run("a comparison on a covered line gives a boundary mutation", func(t *testing.T) {
		result, _, _ := computeWith(t, boundaryClass, lineSet(1), nil)

		boundaries := mutationsNamed(result, "BoundaryConditionMutator")
		if len(boundaries) != 1 {
			t.Fatalf("%d boundary mutations, want 1", len(boundaries))
		}
		if boundaries[0].Replacement != "<=" {
			t.Errorf("replacement = %q, want %q", boundaries[0].Replacement, "<=")
		}
	})

	t.Run("an integer literal on a covered line gives an inline constant mutation to 0", func(t *testing.T) {
		source := "public class Test { public static void method() { Integer i = 42; } }"

		result, _, _ := computeWith(t, source, lineSet(1), nil)

		if !hasMutation(result, "InlineConstantMutator", "0") {
			t.Errorf("no InlineConstantMutator mutation with replacement 0 in %v", describeMutations(result))
		}
	})

	t.Run("a line that is not covered gives no mutations", func(t *testing.T) {
		result, _, _ := computeWith(t, incrementClass, lineSet(2), nil)

		if len(result) != 0 {
			t.Errorf("%d mutations, want 0: %v", len(result), describeMutations(result))
		}
	})

	t.Run("several mutations are found on the same line", func(t *testing.T) {
		source := "public class Test { public static void method() { for(integer i = 0; i < 10; ++i){} } }"

		result, _, _ := computeWith(t, source, lineSet(1), nil)

		if len(result) < 3 {
			t.Errorf("%d mutations, want at least 3", len(result))
		}
		for _, want := range [][2]string{
			{"IncrementMutator", "--"},
			{"BoundaryConditionMutator", "<="},
			{"RemoveIncrementsMutator", "i"},
		} {
			if !hasMutation(result, want[0], want[1]) {
				t.Errorf("no %s mutation with replacement %q in %v", want[0], want[1], describeMutations(result))
			}
		}
	})

	t.Run("the returned parse holds the token stream", func(t *testing.T) {
		_, parsed, _ := computeWith(t, incrementClass, lineSet(1), nil)

		if parsed == nil || parsed.Tokens == nil || len(parsed.Tokens.GetAllTokens()) == 0 {
			t.Error("no tokens in the returned parse")
		}
	})

	t.Run("a parse that is given is used and returned", func(t *testing.T) {
		given := mutator.Parse(incrementClass)

		mutations, parsed, err := (&MutantGenerator{}).Compute(incrementClass, lineSet(1), nil, nil, nil, nil, given)

		if err != nil {
			t.Fatal(err)
		}
		if parsed != given {
			t.Error("the returned parse is not the one given")
		}
		if len(mutations) == 0 {
			t.Error("no mutations")
		}
	})

	t.Run("with allowed lines only mutations on those lines are returned", func(t *testing.T) {
		source := strings.Join([]string{
			"public class Test {",
			"  public static void method() {",
			"    Integer i = 0;",
			"    ++i;",
			"  }",
			"}",
		}, "\n")

		result, _, err := (&MutantGenerator{}).Compute(source, lineSet(3, 4), nil, nil, nil, lineSet(3), nil)

		if err != nil {
			t.Fatal(err)
		}
		if len(mutationsNamed(result, "InlineConstantMutator")) == 0 {
			t.Errorf("no InlineConstantMutator mutation in %v", describeMutations(result))
		}
		for _, mutation := range result {
			if line := mutation.Start.GetLine(); line != 3 {
				t.Errorf("mutation of %s on line %d, want only line 3", mutation.Name, line)
			}
		}
	})
}

func TestMutantGeneratorComputeSkipPatterns(t *testing.T) {
	skipPatterns, err := CompileSkipPatterns([]string{`System\.debug`})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("a line matching a skip pattern gives no mutations", func(t *testing.T) {
		source := strings.Join([]string{
			"public class Test {",
			"  public static void method() {",
			"    System.debug(x);",
			"    ++i;",
			"  }",
			"}",
		}, "\n")

		result, _, err := (&MutantGenerator{}).Compute(source, lineSet(3, 4), nil, nil, skipPatterns, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		for _, mutation := range result {
			if mutation.Start.GetLine() == 3 {
				t.Errorf("mutation of %s on line 3", mutation.Name)
			}
		}
	})

	t.Run("the pattern is matched against each line of the source", func(t *testing.T) {
		source := strings.Join([]string{
			"public class Test {",
			"  public static void method() {",
			"    System.debug(5 < 10);",
			"    Integer j = 5 < 10 ? 1 : 0;",
			"  }",
			"}",
		}, "\n")

		result, _, err := (&MutantGenerator{}).Compute(source, lineSet(3, 4), nil, nil, skipPatterns, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		onLine4 := 0
		for _, mutation := range result {
			switch mutation.Start.GetLine() {
			case 3:
				t.Errorf("mutation of %s on line 3", mutation.Name)
			case 4:
				onLine4++
			}
		}
		if onLine4 == 0 {
			t.Error("no mutations on line 4")
		}
	})
}

func TestMutantGeneratorComputeFilter(t *testing.T) {
	arithmeticOnly := []struct {
		name    string
		include []string
	}{
		{"include with the name of the registry", []string{"ArithmeticOperator"}},
		{"include with the name in lower case", []string{"arithmeticoperator"}},
		{"include with the name in upper case", []string{"ARITHMETICOPERATOR"}},
	}
	for _, c := range arithmeticOnly {
		t.Run(c.name+" returns only the 3 mutations of that mutator", func(t *testing.T) {
			result, _, warnings := computeWith(t, arithmeticClass, lineSet(1), &MutatorFilter{Include: c.include})

			if len(result) != 3 {
				t.Errorf("%d mutations, want 3: %v", len(result), describeMutations(result))
			}
			assertAllNamed(t, result, "ArithmeticOperatorMutator")
			if len(warnings) != 0 {
				t.Errorf("warnings = %q, want none", warnings)
			}
		})
	}

	t.Run("exclude removes the mutations of the named mutator", func(t *testing.T) {
		withExclude, _, _ := computeWith(t, incrementClass, lineSet(1), &MutatorFilter{Exclude: []string{"Increment"}})
		withAll, _, _ := computeWith(t, incrementClass, lineSet(1), nil)

		assertNoneNamed(t, withExclude, "IncrementMutator")
		if len(withExclude) >= len(withAll) {
			t.Errorf("%d mutations with the exclusion, %d without, want fewer", len(withExclude), len(withAll))
		}
	})

	t.Run("exclude of one mutator keeps the mutations of the others", func(t *testing.T) {
		withExclude, _, _ := computeWith(t, arithmeticClass, lineSet(1), &MutatorFilter{Exclude: []string{"ArithmeticOperator"}})
		withAll, _, _ := computeWith(t, arithmeticClass, lineSet(1), nil)

		assertNoneNamed(t, withExclude, "ArithmeticOperatorMutator")
		if len(withExclude) >= len(withAll) {
			t.Errorf("%d mutations with the exclusion, %d without, want fewer", len(withExclude), len(withAll))
		}
		if len(withExclude) == 0 {
			t.Error("no mutations of the other mutators")
		}
	})

	t.Run("an unknown name in include is reported through Warn and the known name is used", func(t *testing.T) {
		result, _, warnings := computeWith(t, arithmeticClass, lineSet(1), &MutatorFilter{Include: []string{"ArithmeticOperator", "NonExistentMutator"}})

		if len(result) != 3 {
			t.Errorf("%d mutations, want 3: %v", len(result), describeMutations(result))
		}
		assertAllNamed(t, result, "ArithmeticOperatorMutator")
		if want := []string{"Unknown mutator name: 'nonexistentmutator' — skipping"}; !reflect.DeepEqual(warnings, want) {
			t.Errorf("warnings = %q, want %q", warnings, want)
		}
	})

	t.Run("an unknown name with a nil Warn is not reported", func(t *testing.T) {
		result, _, err := (&MutantGenerator{}).Compute(arithmeticClass, lineSet(1), nil, &MutatorFilter{Include: []string{"ArithmeticOperator", "NonExistentMutator"}}, nil, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		if len(result) != 3 {
			t.Errorf("%d mutations, want 3", len(result))
		}
	})

	t.Run("include of only unknown names is an error", func(t *testing.T) {
		_, _, err := (&MutantGenerator{}).Compute(arithmeticClass, lineSet(1), nil, &MutatorFilter{Include: []string{"NonExistentMutator"}}, nil, nil, nil)

		if want := "All mutators have been excluded by configuration"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("exclude of every mutator is an error", func(t *testing.T) {
		_, _, err := (&MutantGenerator{}).Compute(arithmeticClass, lineSet(1), nil, &MutatorFilter{Exclude: allMutatorNames}, nil, nil, nil)

		if want := "All mutators have been excluded by configuration"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("the names of the registry are the 26 names of upstream in the same order", func(t *testing.T) {
		var names []string
		for _, entry := range mutator.Registry {
			names = append(names, entry.Name)
		}

		if !reflect.DeepEqual(names, allMutatorNames) {
			t.Errorf("registry names = %v, want %v", names, allMutatorNames)
		}
	})

	withoutNames := []struct {
		name   string
		filter *MutatorFilter
	}{
		{"a nil filter", nil},
		{"a filter without include and exclude", &MutatorFilter{}},
		{"an empty include", &MutatorFilter{Include: []string{}}},
		{"an empty exclude", &MutatorFilter{Exclude: []string{}}},
	}
	for _, c := range withoutNames {
		t.Run(c.name+" uses every mutator and gives no warning", func(t *testing.T) {
			withFilter, _, warnings := computeWith(t, incrementClass, lineSet(1), c.filter)
			withoutFilter, _, err := (&MutantGenerator{}).Compute(incrementClass, lineSet(1), nil, nil, nil, nil, nil)

			if err != nil {
				t.Fatal(err)
			}
			if len(withoutFilter) == 0 {
				t.Fatal("no mutations without a filter")
			}
			if len(withFilter) != len(withoutFilter) {
				t.Errorf("%d mutations, want %d", len(withFilter), len(withoutFilter))
			}
			if len(warnings) != 0 {
				t.Errorf("warnings = %q, want none", warnings)
			}
		})
	}

	t.Run("include of one mutator returns no mutation of another", func(t *testing.T) {
		result, _, _ := computeWith(t, arithmeticClass, lineSet(1), &MutatorFilter{Include: []string{"BoundaryCondition"}})

		assertAllNamed(t, result, "BoundaryConditionMutator")
		assertNoneNamed(t, result, "ArithmeticOperatorMutator")
	})
}

func firstNamed(t *testing.T, mutations []*mutator.Mutation, name string) *mutator.Mutation {
	t.Helper()
	named := mutationsNamed(mutations, name)
	if len(named) == 0 {
		t.Fatalf("no mutation of %s in %v", name, describeMutations(mutations))
	}
	return named[0]
}

func describeMutations(mutations []*mutator.Mutation) []string {
	described := make([]string, len(mutations))
	for index, mutation := range mutations {
		described[index] = mutation.Name + ":" + mutation.Replacement
	}
	return described
}

func TestMutantGeneratorMutateMany(t *testing.T) {
	generator := &MutantGenerator{}

	t.Run("one increment mutation replaces the increment", func(t *testing.T) {
		mutations, parsed, _ := computeWith(t, incrementClass, lineSet(1), nil)
		increment := firstNamed(t, mutations, "IncrementMutator")

		result, err := generator.MutateMany([]*mutator.Mutation{increment}, parsed.Tokens)

		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(incrementClass, "++i;", "--i;", 1); result != want {
			t.Errorf("got  %q\nwant %q", result, want)
		}
	})

	t.Run("one boundary mutation replaces the comparison", func(t *testing.T) {
		mutations, parsed, _ := computeWith(t, boundaryClass, lineSet(1), nil)
		boundary := firstNamed(t, mutations, "BoundaryConditionMutator")

		result, err := generator.MutateMany([]*mutator.Mutation{boundary}, parsed.Tokens)

		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(boundaryClass, "5 < 10", "5 <= 10", 1); result != want {
			t.Errorf("got  %q\nwant %q", result, want)
		}
	})

	bothIncrements := strings.NewReplacer("++i", "--i", "++j", "--j").Replace(twoMethodsClass)
	orders := []struct {
		name  string
		order [2]int
	}{
		{"two mutations on different lines are both applied", [2]int{0, 1}},
		{"two mutations given in reverse token order are both applied", [2]int{1, 0}},
	}
	for _, c := range orders {
		t.Run(c.name, func(t *testing.T) {
			mutations, parsed, _ := computeWith(t, twoMethodsClass, lineSet(2, 3), nil)
			increments := mutationsNamed(mutations, "IncrementMutator")
			if len(increments) != 2 {
				t.Fatalf("%d increment mutations, want 2", len(increments))
			}

			result, err := generator.MutateMany([]*mutator.Mutation{increments[c.order[0]], increments[c.order[1]]}, parsed.Tokens)

			if err != nil {
				t.Fatal(err)
			}
			if result != bothIncrements {
				t.Errorf("got  %q\nwant %q", result, bothIncrements)
			}
		})
	}

	t.Run("no mutations return the source unchanged", func(t *testing.T) {
		source := "public class Test { public static void method() { integer i = 0; } }"
		_, parsed, _ := computeWith(t, source, lineSet(1), nil)

		result, err := generator.MutateMany(nil, parsed.Tokens)

		if err != nil {
			t.Fatal(err)
		}
		if result != source {
			t.Errorf("got  %q\nwant %q", result, source)
		}
	})

	t.Run("whitespace and comments outside the replaced tokens are kept", func(t *testing.T) {
		source := "public class Test {\n\t// counts up\n\tpublic static void method() {\n\t\tinteger i = 0;   /* start */\n\t\t++i;\n\t}\n}\n"
		mutations, parsed, _ := computeWith(t, source, lineSet(5), nil)
		increment := firstNamed(t, mutations, "IncrementMutator")

		result, err := generator.MutateMany([]*mutator.Mutation{increment}, parsed.Tokens)

		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(source, "++i;", "--i;", 1); result != want {
			t.Errorf("got  %q\nwant %q", result, want)
		}
	})

	t.Run("the token stream gives the same result after an earlier use", func(t *testing.T) {
		mutations, parsed, _ := computeWith(t, twoMethodsClass, lineSet(2, 3), nil)
		increments := mutationsNamed(mutations, "IncrementMutator")
		if len(increments) != 2 {
			t.Fatalf("%d increment mutations, want 2", len(increments))
		}

		if _, err := generator.MutateMany(increments[:1], parsed.Tokens); err != nil {
			t.Fatal(err)
		}
		result, err := generator.MutateMany(increments[1:], parsed.Tokens)

		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(twoMethodsClass, "++j", "--j", 1); result != want {
			t.Errorf("got  %q\nwant %q", result, want)
		}
	})

	t.Run("the same mutation twice is an overlapping ranges error", func(t *testing.T) {
		mutations, parsed, _ := computeWith(t, incrementClass, lineSet(1), nil)
		increment := firstNamed(t, mutations, "IncrementMutator")
		_, err := generator.MutateMany([]*mutator.Mutation{increment, increment}, parsed.Tokens)

		if err == nil {
			t.Fatal("no error")
		}
		if want := fmt.Sprintf("mutateMany: overlapping token ranges (token %d ≤ %d)", increment.Start.GetTokenIndex(), increment.End.GetTokenIndex()); err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})
}

// tokenWithText returns the first token of the parse with the given text.
func tokenWithText(t *testing.T, parsed *mutator.Parsed, text string) antlr.Token {
	t.Helper()
	for _, token := range parsed.Tokens.GetAllTokens() {
		if token.GetText() == text {
			return token
		}
	}
	t.Fatalf("no token with text %q", text)
	return nil
}

func TestMutationPosition(t *testing.T) {
	t.Run("a nil start token is an error", func(t *testing.T) {
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", End: &fakeToken{line: 1, stop: 10, text: "42"}, Text: "42"}

		_, err := MutationPosition(mutation)

		if want := "Failed to calculate position for mutation: TestMutation"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("a nil end token is an error", func(t *testing.T) {
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", Start: &fakeToken{line: 1}, Text: "42"}

		_, err := MutationPosition(mutation)

		if want := "Failed to calculate position for mutation: TestMutation"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("a single token gives the column of its first character and the column after its last", func(t *testing.T) {
		parsed := mutator.Parse("hello world")
		world := tokenWithText(t, parsed, "world")
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "foo", Start: world, End: world, Text: "world"}

		got, err := MutationPosition(mutation)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 1, Column: 7}, End: Position{Line: 1, Column: 12}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})

	t.Run("an end token whose text has a line break ends on the next line", func(t *testing.T) {
		token := &fakeToken{line: 1, column: 0, start: 0, stop: 10, text: "line1\nline2"}
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "x", Start: token, End: token, Text: "line1\nline2"}

		got, err := MutationPosition(mutation)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 1, Column: 1}, End: Position{Line: 2, Column: 6}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})

	t.Run("an end token with empty text ends where that token starts", func(t *testing.T) {
		mutation := &mutator.Mutation{
			Name:        "TestMutation",
			Replacement: "",
			Start:       &fakeToken{line: 3, column: 4, start: 20, stop: 24, text: "hello"},
			End:         &fakeToken{line: 3, column: 9, start: 25, stop: 25, text: ""},
			Text:        "hello",
		}

		got, err := MutationPosition(mutation)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 3, Column: 5}, End: Position{Line: 3, Column: 10}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})

	t.Run("a mutation over tokens on two lines starts on the first and ends on the second", func(t *testing.T) {
		source := "public class T {\n  Integer f() {\n    return 1 +\n      22;\n  }\n}"
		parsed := mutator.Parse(source)
		mutation := &mutator.Mutation{Name: "TestMutation", Start: tokenWithText(t, parsed, "1"), End: tokenWithText(t, parsed, "22")}

		got, err := MutationPosition(mutation)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 3, Column: 12}, End: Position{Line: 4, Column: 9}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})

	t.Run("a mutation found by a mutator has the position of the replaced operator", func(t *testing.T) {
		mutations, _, _ := computeWith(t, incrementClass, lineSet(1), nil)
		increment := firstNamed(t, mutations, "IncrementMutator")
		column := strings.Index(incrementClass, "++i") + 1

		got, err := MutationPosition(increment)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 1, Column: column}, End: Position{Line: 1, Column: column + 2}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})

	// U+1F600 is one code point and two UTF-16 units.  The token "1" is
	// the 24th character of the line counted in code points.
	t.Run("columns count code points", func(t *testing.T) {
		source := "String s = '\U0001F600'; x = 1 + 2;"
		parsed := mutator.Parse(source)
		mutation := &mutator.Mutation{Name: "TestMutation", Start: tokenWithText(t, parsed, "1"), End: tokenWithText(t, parsed, "2")}
		column := len([]rune(source[:strings.Index(source, "1 + 2")])) + 1

		got, err := MutationPosition(mutation)

		if err != nil {
			t.Fatal(err)
		}
		want := Location{Start: Position{Line: 1, Column: column}, End: Position{Line: 1, Column: column + 5}}
		if got != want {
			t.Errorf("location = %+v, want %+v", got, want)
		}
	})
}

func TestMutationOriginalText(t *testing.T) {
	t.Run("a nil start token is an error", func(t *testing.T) {
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", End: &fakeToken{stop: 10}, Text: "42"}

		_, err := MutationOriginalText(mutation, "class TestClass {}")

		if want := "Failed to extract original text for mutation: TestMutation"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("a nil end token is an error", func(t *testing.T) {
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", Start: &fakeToken{start: 0}, Text: "42"}

		_, err := MutationOriginalText(mutation, "class TestClass {}")

		if want := "Failed to extract original text for mutation: TestMutation"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("an empty source is an error", func(t *testing.T) {
		mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", Start: &fakeToken{start: 0}, End: &fakeToken{stop: 5}, Text: "hello"}

		_, err := MutationOriginalText(mutation, "")

		if want := "Failed to extract original text for mutation: TestMutation"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	offsets := []struct {
		name   string
		source string
		start  int
		stop   int
		want   string
	}{
		{"offsets inside the source give the text between them, both included", "hello world", 6, 10, "world"},
		{"offsets of the last character give that character", "abc", 2, 2, "c"},
		{"offsets from the first character", "hello world", 0, 4, "hello"},
	}
	for _, c := range offsets {
		t.Run(c.name, func(t *testing.T) {
			mutation := &mutator.Mutation{Name: "TestMutation", Replacement: "0", Start: &fakeToken{start: c.start}, End: &fakeToken{stop: c.stop}, Text: c.want}

			got, err := MutationOriginalText(mutation, c.source)

			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("text = %q, want %q", got, c.want)
			}
		})
	}

	t.Run("tokens of a parse give the source text from the first token to the last", func(t *testing.T) {
		source := "public class T {\n  Integer f() {\n    return 1 +\n      22;\n  }\n}"
		parsed := mutator.Parse(source)
		mutation := &mutator.Mutation{Name: "TestMutation", Start: tokenWithText(t, parsed, "1"), End: tokenWithText(t, parsed, "22")}

		got, err := MutationOriginalText(mutation, source)

		if err != nil {
			t.Fatal(err)
		}
		if want := "1 +\n      22"; got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
	})

	t.Run("a mutation found by a mutator gives the replaced operator", func(t *testing.T) {
		mutations, _, _ := computeWith(t, incrementClass, lineSet(1), nil)
		increment := firstNamed(t, mutations, "IncrementMutator")

		got, err := MutationOriginalText(increment, incrementClass)

		if err != nil {
			t.Fatal(err)
		}
		if got != "++" {
			t.Errorf("text = %q, want %q", got, "++")
		}
	})

	t.Run("offsets count code points", func(t *testing.T) {
		source := "String s = '\U0001F600'; x = 1 + 2;"
		parsed := mutator.Parse(source)
		mutation := &mutator.Mutation{Name: "TestMutation", Start: tokenWithText(t, parsed, "1"), End: tokenWithText(t, parsed, "2")}

		got, err := MutationOriginalText(mutation, source)

		if err != nil {
			t.Fatal(err)
		}
		if got != "1 + 2" {
			t.Errorf("text = %q, want %q", got, "1 + 2")
		}
	})
}

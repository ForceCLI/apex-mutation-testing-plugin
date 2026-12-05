package mutator

import (
	"strings"
	"testing"
)

// Transcribed from test/integration/mutantGeneratorFiltering.integration.test.ts.
//
// Upstream runs these cases through MutantGenerator.compute, which is not
// part of this package.  The entries of Registry are selected by name
// here, so the cases check the entries and their names, and do not check
// the code that applies an include or exclude filter.
func TestRegistryFiltering(t *testing.T) {
	apexCode := `public class MultiMutatorClass {
    public Integer calculate(Integer a, Integer b) {
        if (a > b) {
            return a + b;
        }
        Integer count = 0;
        count++;
        return count;
    }
}`
	allLines := lines(1, 2, 3, 4, 5, 6, 7, 8, 9)
	compute := func(keep func(name string) bool) []*Mutation {
		var mutators []Mutator
		for _, entry := range Registry {
			if keep(entry.Name) {
				mutators = append(mutators, entry.New(nil))
			}
		}
		return NewListener(mutators, allLines, nil, nil, apexCode).Walk(Parse(apexCode).Tree)
	}
	names := func(mutations []*Mutation) map[string]bool {
		set := map[string]bool{}
		for _, mutation := range mutations {
			set[mutation.Name] = true
		}
		return set
	}

	t.Run("Given no filter, When computing, Then mutations from multiple mutator types returned", func(t *testing.T) {
		mutatorNames := names(compute(func(string) bool { return true }))
		for _, name := range []string{"BoundaryConditionMutator", "ArithmeticOperatorMutator", "IncrementMutator"} {
			if !mutatorNames[name] {
				t.Errorf("no mutation of %s", name)
			}
		}
	})

	t.Run("Given include filter with only BoundaryCondition, When computing on code with arithmetic and boundary, Then only BoundaryCondition mutations returned", func(t *testing.T) {
		result := compute(func(name string) bool { return strings.EqualFold(name, "BoundaryCondition") })
		if len(result) == 0 {
			t.Fatal("no mutations")
		}
		for _, mutation := range result {
			if mutation.Name != "BoundaryConditionMutator" {
				t.Errorf("mutation of %s", mutation.Name)
			}
		}
	})

	t.Run("Given exclude filter with Increment, When computing on code with increments, Then no Increment mutations returned but other mutations present", func(t *testing.T) {
		result := compute(func(name string) bool { return !strings.EqualFold(name, "Increment") })
		if len(result) == 0 {
			t.Fatal("no mutations")
		}
		mutatorNames := names(result)
		if mutatorNames["IncrementMutator"] {
			t.Error("mutation of IncrementMutator")
		}
		if len(mutatorNames) <= 1 {
			t.Errorf("mutations of %d mutators, want more than 1", len(mutatorNames))
		}
	})
}

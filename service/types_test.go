package service

import (
	"reflect"
	"testing"
)

// Transcribed from test/unit/type/TestMethodId.test.ts and
// test/unit/type/skippedTestClass.test.ts.

func TestQualifyTestMethod(t *testing.T) {
	cases := []struct {
		className  string
		methodName string
		want       string
	}{
		{"FooTest", "testA", "FooTest.testA"},
		{"ns.FooTest", "testA", "ns.FooTest.testA"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			if got := QualifyTestMethod(c.className, c.methodName); got != c.want {
				t.Errorf("QualifyTestMethod(%q, %q) = %q, want %q", c.className, c.methodName, got, c.want)
			}
		})
	}
}

func TestTestClassOfAndTestMethodOf(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		wantClass  string
		wantMethod string
	}{
		{"an id with a namespace is split at the last dot", "ns.FooTest.testA", "ns.FooTest", "testA"},
		{"an id without a namespace is split at its dot", "FooTest.testA", "FooTest", "testA"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := TestClassOf(c.id); got != c.wantClass {
				t.Errorf("TestClassOf(%q) = %q, want %q", c.id, got, c.wantClass)
			}
			if got := TestMethodOf(c.id); got != c.wantMethod {
				t.Errorf("TestMethodOf(%q) = %q, want %q", c.id, got, c.wantMethod)
			}
		})
	}
}

func TestToTestItems(t *testing.T) {
	cases := []struct {
		name string
		ids  []string
		want []TestItem
	}{
		{
			name: "ids qualified from classes with and without a namespace give the classes and methods back",
			ids: []string{
				QualifyTestMethod("FooTest", "testA"),
				QualifyTestMethod("FooTest", "testB"),
				QualifyTestMethod("ns.BarTest", "testA"),
			},
			want: []TestItem{
				{ClassName: "FooTest", TestMethods: []string{"testA", "testB"}},
				{ClassName: "ns.BarTest", TestMethods: []string{"testA"}},
			},
		},
		{
			name: "ids of two classes in alternation are grouped by class in the order classes and methods first appear",
			ids: []string{
				QualifyTestMethod("A", "a"),
				QualifyTestMethod("B", "a"),
				QualifyTestMethod("A", "b"),
			},
			want: []TestItem{
				{ClassName: "A", TestMethods: []string{"a", "b"}},
				{ClassName: "B", TestMethods: []string{"a"}},
			},
		},
		{
			name: "one id gives one item",
			ids:  []string{QualifyTestMethod("FooTest", "testA")},
			want: []TestItem{{ClassName: "FooTest", TestMethods: []string{"testA"}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ToTestItems(c.ids); !reflect.DeepEqual(got, c.want) {
				t.Errorf("ToTestItems(%v) = %v, want %v", c.ids, got, c.want)
			}
		})
	}
}

func TestAttachSuiteProvenance(t *testing.T) {
	t.Run("nil origins return every entry unchanged", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "BadTest", Reason: ReasonNoCoverage}}

		got := AttachSuiteProvenance(skipped, nil)

		if !reflect.DeepEqual(got, skipped) {
			t.Errorf("got %v, want %v", got, skipped)
		}
	})

	t.Run("origins keyed in lower case match a class name that differs in case", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "BadTest", Reason: ReasonNoCoverage}}
		origins := map[string][]string{"badtest": {"SmokeSuite"}}

		got := AttachSuiteProvenance(skipped, origins)

		if !reflect.DeepEqual(got[0].SuiteNames, []string{"SmokeSuite"}) {
			t.Errorf("suite names = %v, want [SmokeSuite]", got[0].SuiteNames)
		}
	})

	t.Run("a class without an entry in origins gets no suite names", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "BadTest", Reason: ReasonNoCoverage}}
		origins := map[string][]string{"othertest": {"SmokeSuite"}}

		got := AttachSuiteProvenance(skipped, origins)

		if got[0].SuiteNames != nil {
			t.Errorf("suite names = %v, want nil", got[0].SuiteNames)
		}
	})

	t.Run("the input slice and its entries are not changed", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "BadTest", Reason: ReasonNoCoverage}}
		origins := map[string][]string{"badtest": {"SmokeSuite"}}

		got := AttachSuiteProvenance(skipped, origins)

		if &got[0] == &skipped[0] {
			t.Error("the result is the input slice")
		}
		if skipped[0].SuiteNames != nil {
			t.Errorf("suite names of the input entry = %v, want nil", skipped[0].SuiteNames)
		}
	})

	t.Run("the detail of a class that does not compile is kept", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "BrokenTest", Reason: ReasonDoesNotCompile, Detail: "Invalid type: Dep"}}
		origins := map[string][]string{"brokentest": {"SmokeSuite"}}

		got := AttachSuiteProvenance(skipped, origins)

		want := SkippedTestClass{
			ClassName:  "BrokenTest",
			Reason:     ReasonDoesNotCompile,
			Detail:     "Invalid type: Dep",
			SuiteNames: []string{"SmokeSuite"},
		}
		if !reflect.DeepEqual(got[0], want) {
			t.Errorf("got %v, want %v", got[0], want)
		}
	})

	t.Run("a class named Constructor with empty origins is returned unchanged", func(t *testing.T) {
		skipped := []SkippedTestClass{{ClassName: "Constructor", Reason: ReasonNoCoverage}}

		got := AttachSuiteProvenance(skipped, map[string][]string{})

		if !reflect.DeepEqual(got, skipped) {
			t.Errorf("got %v, want %v", got, skipped)
		}
	})
}

func TestReducePerimeter(t *testing.T) {
	cases := []struct {
		name      string
		perimeter []string
		skipped   []SkippedTestClass
		want      []string
	}{
		{
			name:      "a skipped entry in the middle is removed and the order of the others is kept",
			perimeter: []string{"FooTest", "BarTest", "BazTest"},
			skipped:   []SkippedTestClass{{ClassName: "BarTest", Reason: ReasonNoCoverage}},
			want:      []string{"FooTest", "BazTest"},
		},
		{
			name:      "a skipped name that differs only in case removes nothing",
			perimeter: []string{"BarTest"},
			skipped:   []SkippedTestClass{{ClassName: "bartest", Reason: ReasonNoCoverage}},
			want:      []string{"BarTest"},
		},
		{
			name:      "an empty skip list returns the perimeter unchanged",
			perimeter: []string{"FooTest", "BarTest"},
			skipped:   []SkippedTestClass{},
			want:      []string{"FooTest", "BarTest"},
		},
		{
			name:      "skipping every entry gives an empty result",
			perimeter: []string{"FooTest", "BarTest"},
			skipped: []SkippedTestClass{
				{ClassName: "FooTest", Reason: ReasonNoCoverage},
				{ClassName: "BarTest", Reason: ReasonNoCoverage},
			},
			want: []string{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ReducePerimeter(c.perimeter, c.skipped); !reflect.DeepEqual(got, c.want) {
				t.Errorf("ReducePerimeter(%v, %v) = %v, want %v", c.perimeter, c.skipped, got, c.want)
			}
		})
	}
}

func TestTestSet(t *testing.T) {
	t.Run("ids are kept in the order of insertion and a repeated id is added once", func(t *testing.T) {
		set := NewTestSet("b", "a")
		set.Add("c")
		set.Add("a")

		if got := set.IDs(); !reflect.DeepEqual(got, []string{"b", "a", "c"}) {
			t.Errorf("IDs() = %v, want [b a c]", got)
		}
		if set.Len() != 3 {
			t.Errorf("Len() = %d, want 3", set.Len())
		}
		if !set.Has("a") || set.Has("d") {
			t.Errorf("Has(a) = %t, Has(d) = %t, want true and false", set.Has("a"), set.Has("d"))
		}
	})

	t.Run("a nil set is empty", func(t *testing.T) {
		var set *TestSet

		if set.Len() != 0 || set.Has("a") || set.IDs() != nil {
			t.Errorf("Len() = %d, Has(a) = %t, IDs() = %v, want 0, false and nil", set.Len(), set.Has("a"), set.IDs())
		}
		if got := set.Sorted(); len(got) != 0 {
			t.Errorf("Sorted() = %v, want empty", got)
		}
	})

	t.Run("Sorted returns a sorted copy and leaves the order of insertion", func(t *testing.T) {
		set := NewTestSet("FooTest.b", "BarTest.a", "FooTest.a", "fooTest.a")

		sorted := set.Sorted()

		if want := []string{"BarTest.a", "FooTest.a", "FooTest.b", "fooTest.a"}; !reflect.DeepEqual(sorted, want) {
			t.Errorf("Sorted() = %v, want %v", sorted, want)
		}
		if want := []string{"FooTest.b", "BarTest.a", "FooTest.a", "fooTest.a"}; !reflect.DeepEqual(set.IDs(), want) {
			t.Errorf("IDs() after Sorted() = %v, want %v", set.IDs(), want)
		}
	})

	// U+FF5E is one UTF-16 unit, 0xFF5E.  U+1F600 is two units, the first
	// of which is 0xD83D, so it sorts first by UTF-16 units and last by
	// code points.
	t.Run("Sorted compares UTF-16 code units", func(t *testing.T) {
		set := NewTestSet("\uff5e", "\U0001F600", "a")

		if want := []string{"a", "\U0001F600", "\uff5e"}; !reflect.DeepEqual(set.Sorted(), want) {
			t.Errorf("Sorted() = %q, want %q", set.Sorted(), want)
		}
	})
}

func TestLineTests(t *testing.T) {
	t.Run("lines and tests are kept in the order they were first recorded", func(t *testing.T) {
		perLine := NewLineTests()
		perLine.Add(7, "T.b")
		perLine.Add(3, "T.a")
		perLine.Add(7, "T.a")
		perLine.Add(7, "T.b")

		if got := perLine.Lines(); !reflect.DeepEqual(got, []int{7, 3}) {
			t.Errorf("Lines() = %v, want [7 3]", got)
		}
		if got := perLine.Get(7).IDs(); !reflect.DeepEqual(got, []string{"T.b", "T.a"}) {
			t.Errorf("Get(7) = %v, want [T.b T.a]", got)
		}
		if got := perLine.Get(3).IDs(); !reflect.DeepEqual(got, []string{"T.a"}) {
			t.Errorf("Get(3) = %v, want [T.a]", got)
		}
	})

	t.Run("a line that was not recorded has a nil set", func(t *testing.T) {
		if got := NewLineTests().Get(1); got != nil {
			t.Errorf("Get(1) = %v, want nil", got)
		}
	})

	t.Run("Set replaces the tests of a line and keeps the position of the line", func(t *testing.T) {
		perLine := NewLineTests()
		perLine.Add(1, "T.a")
		perLine.Add(2, "T.a")
		perLine.Set(1, NewTestSet("T.c"))
		perLine.Set(5, NewTestSet("T.d"))

		if got := perLine.Lines(); !reflect.DeepEqual(got, []int{1, 2, 5}) {
			t.Errorf("Lines() = %v, want [1 2 5]", got)
		}
		if got := perLine.Get(1).IDs(); !reflect.DeepEqual(got, []string{"T.c"}) {
			t.Errorf("Get(1) = %v, want [T.c]", got)
		}
	})

	t.Run("Covered returns the recorded lines as a set", func(t *testing.T) {
		perLine := NewLineTests()
		perLine.Add(4, "T.a")
		perLine.Add(9, "T.a")

		if got := perLine.Covered(); !reflect.DeepEqual(got, map[int]bool{4: true, 9: true}) {
			t.Errorf("Covered() = %v, want lines 4 and 9", got)
		}
	})
}

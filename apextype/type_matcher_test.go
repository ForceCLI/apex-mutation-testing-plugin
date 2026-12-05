package apextype

import (
	"slices"
	"testing"
)

// fakeSchema is a schema provider that records the calls it receives.
type fakeSchema struct {
	fieldType    Type
	hasFieldType bool

	describeCalls  [][]string
	fieldTypeCalls [][2]string
}

func (s *fakeSchema) Describe(names []string) error {
	s.describeCalls = append(s.describeCalls, slices.Clone(names))
	return nil
}

func (s *fakeSchema) FieldType(typeName, fieldPath string) (Type, bool) {
	s.fieldTypeCalls = append(s.fieldTypeCalls, [2]string{typeName, fieldPath})
	return s.fieldType, s.hasFieldType
}

// assertCollected asserts the collected types as a set, as upstream's
// collectedTypes is one.
func assertCollected(t *testing.T, matcher interface{ Collected() []string }, want ...string) {
	t.Helper()
	got := slices.Clone(matcher.Collected())
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("collected %q, want %q", got, want)
	}
}

// Transcribed from the ApexClassTypeMatcher cases of
// test/unit/service/typeMatcher.test.ts.
func TestClassMatcher(t *testing.T) {
	newSUT := func() *ClassMatcher {
		return NewClassMatcher([]string{"MyService", "AccountHandler", "Utils"})
	}

	t.Run("Given a known Apex class type, When matches is called, Then it returns true", func(t *testing.T) {
		for _, typeName := range []string{"MyService", "AccountHandler", "Utils"} {
			t.Run("for "+typeName, func(t *testing.T) {
				if !newSUT().Matches(typeName) {
					t.Errorf("Matches(%q) = false", typeName)
				}
			})
		}
	})

	t.Run("Given an unknown type, When matches is called, Then it returns false", func(t *testing.T) {
		for _, typeName := range []string{"Account", "String", "UnknownClass"} {
			t.Run("for "+typeName, func(t *testing.T) {
				if newSUT().Matches(typeName) {
					t.Errorf("Matches(%q) = true", typeName)
				}
			})
		}
	})

	t.Run("collect", func(t *testing.T) {
		t.Run("Given a matching type, When collect is called, Then it adds the type to collectedTypes", func(t *testing.T) {
			sut := newSUT()
			sut.Collect("MyService")
			if !slices.Contains(sut.Collected(), "MyService") {
				t.Errorf("collected %q, want it to contain MyService", sut.Collected())
			}
		})
		t.Run("Given a non-matching type, When collect is called, Then it does not add the type to collectedTypes", func(t *testing.T) {
			sut := newSUT()
			sut.Collect("UnknownClass")
			if len(sut.Collected()) != 0 {
				t.Errorf("collected %q, want none", sut.Collected())
			}
		})
		t.Run("Given multiple matching types, When collect is called for each, Then collectedTypes contains all of them", func(t *testing.T) {
			sut := newSUT()
			sut.Collect("MyService")
			sut.Collect("Utils")
			assertCollected(t, sut, "MyService", "Utils")
		})
		t.Run("Given the same type collected twice, When collectedTypes is read, Then it contains the type only once", func(t *testing.T) {
			sut := newSUT()
			sut.Collect("MyService")
			sut.Collect("MyService")
			if len(sut.Collected()) != 1 {
				t.Errorf("collected %q, want one type", sut.Collected())
			}
		})
	})

	t.Run("collectedTypes", func(t *testing.T) {
		t.Run("Given no types collected, When collectedTypes is read, Then it returns an empty set", func(t *testing.T) {
			if sut := newSUT(); len(sut.Collected()) != 0 {
				t.Errorf("collected %q, want none", sut.Collected())
			}
		})
	})
}

// Transcribed from the SObjectTypeMatcher cases of
// test/unit/service/typeMatcher.test.ts.
func TestSObjectMatcher(t *testing.T) {
	newSUT := func() (*SObjectMatcher, *fakeSchema) {
		schema := &fakeSchema{}
		return NewSObjectMatcher([]string{"Account", "Contact", "Custom__c"}, schema), schema
	}

	t.Run("Given a known sObject type, When matches is called, Then it returns true", func(t *testing.T) {
		for _, typeName := range []string{"Account", "Contact", "Custom__c"} {
			t.Run("for "+typeName, func(t *testing.T) {
				if sut, _ := newSUT(); !sut.Matches(typeName) {
					t.Errorf("Matches(%q) = false", typeName)
				}
			})
		}
	})

	t.Run("Given an unknown type, When matches is called, Then it returns false", func(t *testing.T) {
		for _, typeName := range []string{"String", "Integer", "MyClass"} {
			t.Run("for "+typeName, func(t *testing.T) {
				if sut, _ := newSUT(); sut.Matches(typeName) {
					t.Errorf("Matches(%q) = true", typeName)
				}
			})
		}
	})

	t.Run("collect", func(t *testing.T) {
		t.Run("Given a matching type, When collect is called, Then it adds the type to collectedTypes", func(t *testing.T) {
			sut, _ := newSUT()
			sut.Collect("Account")
			if !slices.Contains(sut.Collected(), "Account") {
				t.Errorf("collected %q, want it to contain Account", sut.Collected())
			}
		})
		t.Run("Given a non-matching type, When collect is called, Then it does not add the type to collectedTypes", func(t *testing.T) {
			sut, _ := newSUT()
			sut.Collect("String")
			if len(sut.Collected()) != 0 {
				t.Errorf("collected %q, want none", sut.Collected())
			}
		})
		t.Run("Given multiple matching types, When collect is called for each, Then collectedTypes contains all of them", func(t *testing.T) {
			sut, _ := newSUT()
			sut.Collect("Account")
			sut.Collect("Contact")
			assertCollected(t, sut, "Account", "Contact")
		})
		t.Run("Given the same type collected twice, When collectedTypes is read, Then it contains the type only once", func(t *testing.T) {
			sut, _ := newSUT()
			sut.Collect("Account")
			sut.Collect("Account")
			if got := sut.Collected(); !slices.Equal(got, []string{"Account"}) {
				t.Errorf("collected %q, want [Account]", got)
			}
		})
	})

	t.Run("collectedTypes", func(t *testing.T) {
		t.Run("Given no types collected, When collectedTypes is read, Then it returns an empty set", func(t *testing.T) {
			if sut, _ := newSUT(); len(sut.Collected()) != 0 {
				t.Errorf("collected %q, want none", sut.Collected())
			}
		})
	})

	t.Run("populate", func(t *testing.T) {
		t.Run("Given collected types, When populate is called, Then it calls schema.describe with collected types", func(t *testing.T) {
			sut, schema := newSUT()
			sut.Collect("Account")
			sut.Collect("Contact")
			if err := sut.Populate(); err != nil {
				t.Fatalf("Populate: %v", err)
			}
			if !slices.ContainsFunc(schema.describeCalls, func(names []string) bool {
				return slices.Equal(names, []string{"Account", "Contact"})
			}) {
				t.Errorf("describe calls %q, want one with [Account Contact]", schema.describeCalls)
			}
		})
		t.Run("Given no collected types, When populate is called, Then it calls schema.describe with empty array", func(t *testing.T) {
			sut, schema := newSUT()
			if err := sut.Populate(); err != nil {
				t.Fatalf("Populate: %v", err)
			}
			if !slices.ContainsFunc(schema.describeCalls, func(names []string) bool { return len(names) == 0 }) {
				t.Errorf("describe calls %q, want one without names", schema.describeCalls)
			}
		})
		t.Run("Given no schema, When populate is called, Then it resolves without error", func(t *testing.T) {
			matcherWithoutRepo := NewSObjectMatcher([]string{"Account"}, nil)
			if err := matcherWithoutRepo.Populate(); err != nil {
				t.Errorf("Populate: %v", err)
			}
		})
	})

	t.Run("getFieldType", func(t *testing.T) {
		t.Run("Given a described sObject, When getFieldType is called, Then it delegates to schema.resolveFieldType", func(t *testing.T) {
			sut, schema := newSUT()
			schema.fieldType, schema.hasFieldType = String, true
			result, ok := sut.FieldType("Account", "Name")
			if !slices.Contains(schema.fieldTypeCalls, [2]string{"Account", "Name"}) {
				t.Errorf("field type calls %q, want one with Account, Name", schema.fieldTypeCalls)
			}
			if !ok || result != String {
				t.Errorf("FieldType = %q, %v, want %q", result, ok, String)
			}
		})
		t.Run("Given an unknown field, When getFieldType is called, Then it returns undefined", func(t *testing.T) {
			sut, _ := newSUT()
			if result, ok := sut.FieldType("Account", "UnknownField"); ok {
				t.Errorf("FieldType = %q, want none", result)
			}
		})
		t.Run("Given no schema, When getFieldType is called, Then it returns undefined without throwing", func(t *testing.T) {
			matcherWithoutRepo := NewSObjectMatcher([]string{"Account"}, nil)
			if result, ok := matcherWithoutRepo.FieldType("Account", "Name"); ok {
				t.Errorf("FieldType = %q, want none", result)
			}
		})
	})

	t.Run("Given no schema, When constructed without one", func(t *testing.T) {
		t.Run("Then matches still works correctly", func(t *testing.T) {
			matcherWithoutRepo := NewSObjectMatcher([]string{"Account", "Contact"}, nil)
			if !matcherWithoutRepo.Matches("Account") {
				t.Error(`Matches("Account") = false`)
			}
			if matcherWithoutRepo.Matches("Unknown") {
				t.Error(`Matches("Unknown") = true`)
			}
		})
	})
}

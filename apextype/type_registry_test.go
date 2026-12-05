package apextype

import (
	"slices"
	"testing"
)

// voidMethod is the method table most upstream cases build: one method
// named myMethod that returns void.
func voidMethod() map[string]Method {
	return map[string]Method{
		"myMethod": {ReturnType: "void", StartLine: 1, EndLine: 5, Type: Void},
	}
}

// scope returns the variable scopes of one method.  Each pair is a
// variable name and its type name.
func scope(method string, pairs ...string) map[string]map[string]string {
	variables := map[string]string{}
	for index := 0; index+1 < len(pairs); index += 2 {
		variables[pairs[index]] = pairs[index+1]
	}
	return map[string]map[string]string{method: variables}
}

// Transcribed from test/unit/type/TypeRegistry.test.ts.  Upstream's
// resolveType(method) is ResolveReturn and resolveType(method, expression)
// is ResolveExpression.
func TestRegistry(t *testing.T) {
	t.Run("resolveType without expression", func(t *testing.T) {
		t.Run("Given known method name, When resolveType, Then returns method return type as ResolvedType", func(t *testing.T) {
			registry := NewRegistry(map[string]Method{
				"myMethod": {ReturnType: "Integer", StartLine: 1, EndLine: 5, Type: Integer},
			}, nil, nil, nil)
			result, ok := registry.ResolveReturn("myMethod")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "Integer"})
		})

		t.Run("Given method with elementType, When resolveType, Then includes elementType in ResolvedType", func(t *testing.T) {
			registry := NewRegistry(map[string]Method{
				"getItems": {ReturnType: "List<String>", StartLine: 1, EndLine: 5, Type: List, ElementType: "String", HasElementType: true},
			}, nil, nil, nil)
			result, ok := registry.ResolveReturn("getItems")
			assertResolved(t, result, ok, Resolved{Type: List, TypeName: "List<String>", ElementType: "String", HasElementType: true})
		})

		t.Run("Given method without elementType, When resolveType, Then result does NOT contain elementType property", func(t *testing.T) {
			registry := NewRegistry(map[string]Method{
				"myMethod": {ReturnType: "Integer", StartLine: 1, EndLine: 5, Type: Integer},
			}, nil, nil, nil)
			result, ok := registry.ResolveReturn("myMethod")
			if !ok {
				t.Fatal("not resolved")
			}
			assertNoElementType(t, result)
		})

		t.Run("Given unknown method name, When resolveType, Then returns null", func(t *testing.T) {
			registry := NewRegistry(nil, nil, nil, nil)
			result, ok := registry.ResolveReturn("unknownMethod")
			assertUnresolved(t, result, ok)
		})
	})

	t.Run("resolveType with simple variable expression", func(t *testing.T) {
		t.Run("Given variable in method scope, When resolveType with expression, Then resolves variable type", func(t *testing.T) {
			registry := NewRegistry(voidMethod(), scope("myMethod", "x", "String"), nil, nil)
			result, ok := registry.ResolveExpression("myMethod", "x")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "String"})
		})

		t.Run("Given variable not in method scope but in class fields, When resolveType, Then falls back to class fields", func(t *testing.T) {
			registry := NewRegistry(voidMethod(), scope("myMethod"), map[string]string{"field": "Boolean"}, nil)
			result, ok := registry.ResolveExpression("myMethod", "field")
			assertResolved(t, result, ok, Resolved{Type: Boolean, TypeName: "Boolean"})
		})

		t.Run("Given unknown variable, When resolveType, Then returns null", func(t *testing.T) {
			registry := NewRegistry(voidMethod(), scope("myMethod"), nil, nil)
			result, ok := registry.ResolveExpression("myMethod", "unknownVar")
			assertUnresolved(t, result, ok)
		})
	})

	t.Run("resolveType with dotted expression", func(t *testing.T) {
		t.Run("Given dotted expression with known root variable, When resolveType, Then delegates to matcher for field type", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll, fieldType: String, hasFieldType: true}
			registry := NewRegistry(voidMethod(), scope("myMethod", "account", "Account"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "account.Name")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "String"})
			if !slices.Contains(matcher.fieldTypeCalls, [2]string{"Account", "Name"}) {
				t.Errorf("field type calls %q, want one with Account, Name", matcher.fieldTypeCalls)
			}
		})

		t.Run("Given dotted expression with root in class fields, When resolveType, Then resolves via class fields and matcher", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll, fieldType: String, hasFieldType: true}
			registry := NewRegistry(voidMethod(), scope("myMethod"), map[string]string{"contact": "Contact"}, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "contact.Email")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "String"})
			if !slices.Contains(matcher.fieldTypeCalls, [2]string{"Contact", "Email"}) {
				t.Errorf("field type calls %q, want one with Contact, Email", matcher.fieldTypeCalls)
			}
		})

		t.Run("Given dotted expression with unknown root, When resolveType, Then returns null", func(t *testing.T) {
			registry := NewRegistry(voidMethod(), scope("myMethod"), nil, nil)
			result, ok := registry.ResolveExpression("myMethod", "unknown.Field")
			assertUnresolved(t, result, ok)
		})

		t.Run("Given dotted expression where fieldType has no name mapping, When resolveType, Then falls back to rootType as typeName", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll, fieldType: Type("UNMAPPED_TYPE"), hasFieldType: true}
			registry := NewRegistry(voidMethod(), scope("myMethod", "account", "Account"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "account.Name")
			assertResolved(t, result, ok, Resolved{Type: Type("UNMAPPED_TYPE"), TypeName: "Account"})
		})

		t.Run("Given dotted expression where getFieldType returns undefined, When resolveType, Then returns null", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll}
			registry := NewRegistry(voidMethod(), scope("myMethod", "account", "Account"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "account.Name")
			assertUnresolved(t, result, ok)
		})

		// A Go matcher always has FieldType, so a matcher without
		// getFieldType is one whose FieldType reports no type.
		t.Run("Given dotted expression where no matcher has getFieldType, When resolveType, Then returns null", func(t *testing.T) {
			matcher := &fakeMatcher{}
			registry := NewRegistry(voidMethod(), scope("myMethod", "account", "Account"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "account.Name")
			assertUnresolved(t, result, ok)
		})
	})

	t.Run("resolveType with method call expression", func(t *testing.T) {
		t.Run("Given method call expression, When resolveType, Then looks up return type of called method", func(t *testing.T) {
			methods := voidMethod()
			methods["getTotal"] = Method{ReturnType: "Decimal", StartLine: 10, EndLine: 15, Type: Decimal}
			registry := NewRegistry(methods, nil, nil, nil)
			result, ok := registry.ResolveExpression("myMethod", "getTotal()")
			assertResolved(t, result, ok, Resolved{Type: Decimal, TypeName: "Decimal"})
		})

		t.Run("Given method call expression with unknown method, When resolveType, Then returns null", func(t *testing.T) {
			registry := NewRegistry(voidMethod(), nil, nil, nil)
			result, ok := registry.ResolveExpression("myMethod", "unknownMethod()")
			assertUnresolved(t, result, ok)
		})
	})

	t.Run("isNumericOperand", func(t *testing.T) {
		for _, typeName := range []string{"Integer", "Long", "Double", "Decimal"} {
			t.Run("Given variable of numeric type "+typeName+", When isNumericOperand, Then returns true", func(t *testing.T) {
				registry := NewRegistry(nil, scope("myMethod", "n", typeName), nil, nil)
				if !registry.IsNumericOperand("myMethod", "n") {
					t.Error("IsNumericOperand = false")
				}
			})
		}
		for _, typeName := range []string{"String", "Boolean", "Date", "DateTime", "Blob", "Id"} {
			t.Run("Given variable of non-numeric type "+typeName+", When isNumericOperand, Then returns false", func(t *testing.T) {
				registry := NewRegistry(nil, scope("myMethod", "x", typeName), nil, nil)
				if registry.IsNumericOperand("myMethod", "x") {
					t.Error("IsNumericOperand = true")
				}
			})
		}
		t.Run("Given string literal expression, When isNumericOperand, Then returns false", func(t *testing.T) {
			registry := NewRegistry(nil, nil, nil, nil)
			if registry.IsNumericOperand("myMethod", "'hello'") {
				t.Error("IsNumericOperand = true")
			}
		})
		t.Run("Given unresolvable expression, When isNumericOperand, Then returns true (permissive fallback)", func(t *testing.T) {
			registry := NewRegistry(nil, scope("myMethod"), nil, nil)
			if !registry.IsNumericOperand("myMethod", "unknownVar") {
				t.Error("IsNumericOperand = false")
			}
		})
	})

	t.Run("isNumericReturn", func(t *testing.T) {
		numeric := []struct {
			returnType string
			apexType   Type
		}{{"Integer", Integer}, {"Long", Long}, {"Double", Double}, {"Decimal", Decimal}}
		for _, c := range numeric {
			t.Run("Given method returning "+c.returnType+", When isNumericReturn, Then returns true", func(t *testing.T) {
				registry := NewRegistry(map[string]Method{
					"myMethod": {ReturnType: c.returnType, StartLine: 1, EndLine: 5, Type: c.apexType},
				}, nil, nil, nil)
				if !registry.IsNumericReturn("myMethod") {
					t.Error("IsNumericReturn = false")
				}
			})
		}
		nonNumeric := []struct {
			returnType string
			apexType   Type
		}{{"String", String}, {"Boolean", Boolean}, {"void", Void}}
		for _, c := range nonNumeric {
			t.Run("Given method returning non-numeric type "+c.returnType+", When isNumericReturn, Then returns false", func(t *testing.T) {
				registry := NewRegistry(map[string]Method{
					"myMethod": {ReturnType: c.returnType, StartLine: 1, EndLine: 5, Type: c.apexType},
				}, nil, nil, nil)
				if registry.IsNumericReturn("myMethod") {
					t.Error("IsNumericReturn = true")
				}
			})
		}
		t.Run("Given unknown method, When isNumericReturn, Then returns false", func(t *testing.T) {
			registry := NewRegistry(nil, nil, nil, nil)
			if registry.IsNumericReturn("unknownMethod") {
				t.Error("IsNumericReturn = true")
			}
		})
	})

	t.Run("PRIMITIVE_TYPE_MAP — each entry must be present", func(t *testing.T) {
		primitives := []struct {
			typeName string
			expected Type
		}{
			{"void", Void},
			{"boolean", Boolean},
			{"integer", Integer},
			{"long", Long},
			{"double", Double},
			{"decimal", Decimal},
			{"string", String},
			{"id", ID},
			{"blob", Blob},
			{"date", Date},
			{"datetime", DateTime},
			{"time", Time},
			{"sobject", SObject},
			{"object", Object},
		}
		for _, c := range primitives {
			t.Run("Given "+c.typeName+" primitive type name, When classifyApexType, Then returns "+string(c.expected)+" (not the VOID fallback)", func(t *testing.T) {
				sut := NewRegistry(nil, scope("m", "x", c.typeName), nil, nil)
				result, ok := sut.ResolveExpression("m", "x")
				if !ok {
					t.Fatal("not resolved")
				}
				if result.Type != c.expected {
					t.Errorf("type %s, want %s", result.Type, c.expected)
				}
			})
		}

		t.Run("Given void type name with a matcher that would match anything, When classifyApexType, Then primitive map takes precedence and returns VOID not OBJECT", func(t *testing.T) {
			greedyMatcher := &fakeMatcher{matches: matchAll}
			sut := NewRegistry(nil, scope("m", "x", "void"), nil, []Matcher{greedyMatcher})
			result, ok := sut.ResolveExpression("m", "x")
			if !ok {
				t.Fatal("not resolved")
			}
			if result.Type != Void {
				t.Errorf("type %s, want %s", result.Type, Void)
			}
		})
	})

	t.Run("APEX_TYPE_TO_NAME map — each entry used in resolveDottedExpression", func(t *testing.T) {
		names := []struct {
			fieldType Type
			expected  string
		}{
			{Void, "void"},
			{Boolean, "Boolean"},
			{Integer, "Integer"},
			{Long, "Long"},
			{Double, "Double"},
			{Decimal, "Decimal"},
			{String, "String"},
			{ID, "ID"},
			{Blob, "Blob"},
			{Date, "Date"},
			{DateTime, "DateTime"},
			{Time, "Time"},
			{SObject, "SObject"},
			{Object, "Object"},
			{List, "List"},
			{Set, "Set"},
			{Map, "Map"},
			{ApexClass, "Object"},
		}
		for _, c := range names {
			t.Run("Given field of ApexType "+string(c.fieldType)+", When resolveDottedExpression returns that type, Then typeName is "+c.expected, func(t *testing.T) {
				matcher := &fakeMatcher{matches: matchAll, fieldType: c.fieldType, hasFieldType: true}
				sut := NewRegistry(nil, scope("m", "obj", "SomeType"), nil, []Matcher{matcher})
				result, ok := sut.ResolveExpression("m", "obj.someField")
				if !ok {
					t.Fatal("not resolved")
				}
				if result.Type != c.fieldType {
					t.Errorf("type %s, want %s", result.Type, c.fieldType)
				}
				if result.TypeName != c.expected {
					t.Errorf("type name %q, want %q", result.TypeName, c.expected)
				}
			})
		}
	})

	t.Run("resolveDottedExpression — rootType guard", func(t *testing.T) {
		t.Run("Given dotted expression with unknown root and a matcher with getFieldType, When resolveType, Then returns null (guard prevents passing undefined to getFieldType)", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll, fieldType: String, hasFieldType: true}
			sut := NewRegistry(nil, scope("m"), nil, []Matcher{matcher})
			result, ok := sut.ResolveExpression("m", "unknownVar.someField")
			assertUnresolved(t, result, ok)
			if len(matcher.fieldTypeCalls) != 0 {
				t.Errorf("field type calls %q, want none", matcher.fieldTypeCalls)
			}
		})
	})

	t.Run("type classification", func(t *testing.T) {
		classifications := []struct {
			typeName string
			expected Type
		}{
			{"void", Void},
			{"Boolean", Boolean},
			{"Integer", Integer},
			{"Long", Long},
			{"Double", Double},
			{"Decimal", Decimal},
			{"String", String},
			{"ID", ID},
			{"Blob", Blob},
			{"Date", Date},
			{"DateTime", DateTime},
			{"Time", Time},
			{"SObject", SObject},
			{"Object", Object},
			{"List<String>", List},
			{"String[]", List},
			{"Set<Integer>", Set},
			{"Map<String,Integer>", Map},
		}
		for _, c := range classifications {
			t.Run("Given variable of type "+c.typeName+", When resolveType, Then classifies as "+string(c.expected), func(t *testing.T) {
				registry := NewRegistry(voidMethod(), scope("myMethod", "x", c.typeName), nil, nil)
				result, ok := registry.ResolveExpression("myMethod", "x")
				if !ok {
					t.Fatal("not resolved")
				}
				if result.Type != c.expected {
					t.Errorf("type %s, want %s", result.Type, c.expected)
				}
				if result.TypeName != c.typeName {
					t.Errorf("type name %q, want %q", result.TypeName, c.typeName)
				}
			})
		}

		t.Run("Given variable type matching a matcher, When resolveType, Then classifies as OBJECT", func(t *testing.T) {
			matcher := &fakeMatcher{matches: matchAll}
			registry := NewRegistry(voidMethod(), scope("myMethod", "acc", "Account"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "acc")
			assertResolved(t, result, ok, Resolved{Type: Object, TypeName: "Account"})
		})

		t.Run("Given variable type not matching any known type or matcher, When resolveType, Then classifies as VOID", func(t *testing.T) {
			matcher := &fakeMatcher{}
			registry := NewRegistry(voidMethod(), scope("myMethod", "x", "UnknownType"), nil, []Matcher{matcher})
			result, ok := registry.ResolveExpression("myMethod", "x")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "UnknownType"})
		})
	})
}

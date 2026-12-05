package apextype

import (
	"slices"
	"testing"
)

// assertCollectCall asserts that Collect was called with a type name.
func assertCollectCall(t *testing.T, matcher *fakeMatcher, typeName string) {
	t.Helper()
	if !slices.Contains(matcher.collectCalls, typeName) {
		t.Errorf("collect calls %q, want one with %q", matcher.collectCalls, typeName)
	}
}

// Transcribed from test/unit/service/typeDiscoverer.test.ts.  Upstream's
// new TypeDiscoverer().withMatcher(m).analyze(code) is Discover(tree,
// matchers), resolveType(method) is ResolveReturn and resolveType(method,
// expression) is ResolveExpression.
func TestDiscover(t *testing.T) {
	t.Run("method return types", func(t *testing.T) {
		t.Run("Given class with method, When analyze, Then registry resolves method return type", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer calculate() {
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveReturn("calculate")
			assertTypeAndName(t, result, ok, Integer, "Integer")
		})

		t.Run("Given class with List return type, When analyze, Then registry resolves with elementType", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public List<String> getNames() {
            return null;
          }
        }
      `)
			result, ok := registry.ResolveReturn("getNames")
			assertTypeAndName(t, result, ok, List, "List<String>")
			assertElementType(t, result, "String")
		})

		t.Run("Given class with Map return type, When analyze, Then registry resolves with elementType", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Map<String,Integer> getMapping() {
            return null;
          }
        }
      `)
			result, ok := registry.ResolveReturn("getMapping")
			assertTypeAndName(t, result, ok, Map, "Map<String,Integer>")
			assertElementType(t, result, "String,Integer")
		})

		t.Run("Given class with array return type, When analyze, Then registry resolves as LIST with elementType", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public String[] getItems() {
            return null;
          }
        }
      `)
			result, ok := registry.ResolveReturn("getItems")
			assertTypeAndName(t, result, ok, List, "String[]")
			assertElementType(t, result, "String")
		})

		t.Run("Given class with unknown return type and no matching matcher, When analyze, Then classifies as VOID", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public UnknownType getData() {
            return null;
          }
        }
      `, &fakeMatcher{})
			result, ok := registry.ResolveReturn("getData")
			assertTypeAndName(t, result, ok, Void, "UnknownType")
		})

		t.Run("Given unknown method, When resolveType, Then returns null", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void doWork() {}
        }
      `)
			result, ok := registry.ResolveReturn("nonExistent")
			assertUnresolved(t, result, ok)
		})
	})

	t.Run("variable scopes", func(t *testing.T) {
		t.Run("Given local variable, When analyze, Then registry resolves variable type scoped to method", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer calculate() {
            String name = 'test';
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("calculate", "name")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
		})

		t.Run("Given formal parameter, When analyze, Then registry resolves parameter type scoped to method", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer calculate(Decimal rate) {
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("calculate", "rate")
			assertResolved(t, result, ok, Resolved{Type: Decimal, TypeName: "decimal"})
		})

		t.Run("Given enhanced-for variable, When analyze, Then registry resolves variable type scoped to method", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            List<Account> accs = new List<Account>();
            for (Account a : accs) {
              System.debug(a);
            }
          }
        }
      `, &fakeMatcher{})
			result, ok := registry.ResolveExpression("process", "a")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "account"})
		})

		t.Run("Given catch clause variable, When analyze, Then registry resolves catch parameter type scoped to method", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            try {
              doSomething();
            } catch (Exception e) {
              System.debug(e);
            }
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "e")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "exception"})
		})

		t.Run("Given catch clause with specific exception type, When analyze, Then registry resolves the specific type", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            try {
              doSomething();
            } catch (DmlException ex) {
              System.debug(ex);
            }
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "ex")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "dmlexception"})
		})

		t.Run("Given multiple catch clauses, When analyze, Then registry resolves all catch parameter types", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            try {
              doSomething();
            } catch (DmlException dmlEx) {
              System.debug(dmlEx);
            } catch (Exception e) {
              System.debug(e);
            }
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "dmlEx")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "dmlexception"})
			result, ok = registry.ResolveExpression("process", "e")
			assertResolved(t, result, ok, Resolved{Type: Void, TypeName: "exception"})
		})

		t.Run("Given variables in different methods, When analyze, Then scopes are isolated", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void methodA() {
            String x = 'hello';
          }
          public void methodB() {
            Integer x = 42;
          }
        }
      `)
			resultA, ok := registry.ResolveExpression("methodA", "x")
			assertResolved(t, resultA, ok, Resolved{Type: String, TypeName: "string"})
			resultB, ok := registry.ResolveExpression("methodB", "x")
			assertResolved(t, resultB, ok, Resolved{Type: Integer, TypeName: "integer"})
		})
	})

	t.Run("class fields", func(t *testing.T) {
		t.Run("Given class field, When analyze, Then registry resolves field type from any method", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          String label;
          public Integer calculate() {
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("calculate", "label")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
		})

		t.Run("Given class field and local variable with same name, When analyze, Then local variable takes precedence", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          String value;
          public void doWork() {
            Integer value = 42;
          }
        }
      `)
			result, ok := registry.ResolveExpression("doWork", "value")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "integer"})
		})
	})

	t.Run("matcher integration", func(t *testing.T) {
		t.Run("Given matchers, When analyze, Then collect is called for each type declaration", func(t *testing.T) {
			matcher := &fakeMatcher{}
			discover(t, `
        public class TestClass {
          String label;
          public Integer calculate(Decimal rate) {
            String name = 'test';
            return 0;
          }
        }
      `, matcher)
			assertCollectCall(t, matcher, "String")
			assertCollectCall(t, matcher, "Decimal")
		})

		t.Run("Given enhanced-for loop, When analyze, Then collect is called with the loop variable type", func(t *testing.T) {
			matcher := &fakeMatcher{}
			discover(t, `
        public class TestClass {
          public void process() {
            List<Account> accs = new List<Account>();
            for (Account a : accs) {
              System.debug(a);
            }
          }
        }
      `, matcher)
			assertCollectCall(t, matcher, "Account")
		})

		t.Run("Given catch clause, When analyze, Then collect is called with the exception type", func(t *testing.T) {
			matcher := &fakeMatcher{}
			discover(t, `
        public class TestClass {
          public void process() {
            try {
              doSomething();
            } catch (DmlException e) {
              System.debug(e);
            }
          }
        }
      `, matcher)
			assertCollectCall(t, matcher, "DmlException")
		})

		t.Run("Given matcher with populate, When analyze, Then populate is called after walk", func(t *testing.T) {
			matcher := &fakeMatcher{}
			discover(t, `
        public class TestClass {
          public void doWork() {}
        }
      `, matcher)
			if matcher.populateCalls == 0 {
				t.Error("Populate was not called")
			}
		})

		// Populate is a required method of a Go matcher, so a matcher
		// without populate is one whose Populate does nothing.
		t.Run("Given matcher without populate, When analyze, Then no error is thrown", func(t *testing.T) {
			if _, err := Discover(parse(`
        public class TestClass {
          public void doWork() {}
        }
      `), []Matcher{NewClassMatcher(nil)}); err != nil {
				t.Errorf("Discover: %v", err)
			}
		})

		t.Run("Given multiple matchers, When analyze, Then all receive collect and populate calls", func(t *testing.T) {
			matcher1, matcher2 := &fakeMatcher{}, &fakeMatcher{}
			discover(t, `
        public class TestClass {
          String label;
          public void doWork() {}
        }
      `, matcher1, matcher2)
			assertCollectCall(t, matcher1, "String")
			assertCollectCall(t, matcher2, "String")
			if matcher1.populateCalls == 0 {
				t.Error("Populate of the first matcher was not called")
			}
			if matcher2.populateCalls == 0 {
				t.Error("Populate of the second matcher was not called")
			}
		})

		t.Run("Given matcher that matches a type, When classifying return type, Then classifies as OBJECT", func(t *testing.T) {
			matcher := &fakeMatcher{matches: func(typeName string) bool { return typeName == "Account" }}
			registry := discover(t, `
        public class TestClass {
          public Account getAccount() {
            return null;
          }
        }
      `, matcher)
			result, ok := registry.ResolveReturn("getAccount")
			assertTypeAndName(t, result, ok, Object, "Account")
		})
	})

	t.Run("edge cases", func(t *testing.T) {
		malformed := []struct {
			name     string
			code     string
			typeName string
		}{
			{"Given List return type with malformed generic, When analyze, Then no elementType", `
        public class TestClass {
          public List getItems() {
            return null;
          }
        }
      `, "List"},
			{"Given Set return type with malformed generic, When analyze, Then no elementType", `
        public class TestClass {
          public Set getItems() {
            return null;
          }
        }
      `, "Set"},
			{"Given Map return type with malformed generic, When analyze, Then no elementType", `
        public class TestClass {
          public Map getItems() {
            return null;
          }
        }
      `, "Map"},
		}
		for _, c := range malformed {
			t.Run(c.name, func(t *testing.T) {
				registry := discover(t, c.code)
				result, ok := registry.ResolveReturn("getItems")
				if !ok {
					t.Fatal("not resolved")
				}
				if result.TypeName != c.typeName {
					t.Errorf("type name %q, want %q", result.TypeName, c.typeName)
				}
				assertNoElementType(t, result)
			})
		}

		t.Run("Given Set return type with proper generic, When analyze, Then elementType is extracted", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Set<Id> getIds() {
            return null;
          }
        }
      `)
			result, ok := registry.ResolveReturn("getIds")
			assertTypeAndName(t, result, ok, Set, "Set<Id>")
			assertElementType(t, result, "Id")
		})
	})

	t.Run("formal parameter with modifier", func(t *testing.T) {
		t.Run("Given formal parameter with annotation, When analyze, Then parameter type is resolved correctly", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer calculate(@AuraEnabled Decimal rate) {
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("calculate", "rate")
			assertResolved(t, result, ok, Resolved{Type: Decimal, TypeName: "decimal"})
		})

		t.Run("Given formal parameter with final modifier, When analyze, Then parameter type is resolved correctly", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public String format(final Integer value) {
            return '';
          }
        }
      `)
			result, ok := registry.ResolveExpression("format", "value")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "integer"})
		})

		t.Run("Given formal parameter with annotation, When analyze, Then collect is called with the annotated parameter type", func(t *testing.T) {
			matcher := &fakeMatcher{}
			discover(t, `
        public class TestClass {
          public void process(@AuraEnabled Account record) {}
        }
      `, matcher)
			assertCollectCall(t, matcher, "Account")
		})
	})

	// "withMatcher fluent API: Given withMatcher call, When chaining, Then
	// returns same instance" has no counterpart: Discover takes the
	// matchers as a slice.

	t.Run("variable tracking — loop and filter edge cases", func(t *testing.T) {
		t.Run("Given local variable declaration, When analyze, Then type name itself is NOT tracked as variable", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            String name = 'test';
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "String")
			assertUnresolved(t, result, ok)
			if _, ok := registry.ResolveExpression("process", "name"); !ok {
				t.Error("name is not resolved")
			}
		})

		t.Run("Given variable declaration with initializer, When analyze, Then variable name (not equals sign) is tracked", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            Integer count = 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "count")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "integer"})
			result, ok = registry.ResolveExpression("process", "=")
			assertUnresolved(t, result, ok)
		})

		t.Run("Given field declaration without initializer, When analyze, Then field is tracked", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          Integer count;
          public void process() {}
        }
      `)
			result, ok := registry.ResolveExpression("process", "count")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "integer"})
			result, ok = registry.ResolveExpression("process", "Integer")
			assertUnresolved(t, result, ok)
		})

		t.Run("Given multiple local variables declared together, When analyze, Then first variable name is extracted via split", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            String greeting = 'hello', farewell = 'bye';
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "greeting")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
		})

		t.Run("Given field with initializer, When analyze, Then field name is extracted correctly via split on equals", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          String label = 'default';
          public void process() {}
        }
      `)
			result, ok := registry.ResolveExpression("process", "label")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
			result, ok = registry.ResolveExpression("process", "l")
			assertUnresolved(t, result, ok)
		})

		t.Run("Given comma is never a direct child of localVariableDeclaration, When analyze, Then comma is not tracked as a variable name", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            Integer a = 0;
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", ",")
			assertUnresolved(t, result, ok)
			result, ok = registry.ResolveExpression("process", "a")
			assertResolved(t, result, ok, Resolved{Type: Integer, TypeName: "integer"})
		})

		t.Run("Given equals sign is never a direct child of localVariableDeclaration, When analyze, Then equals is not tracked as a variable name", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void process() {
            String message = 'hello';
          }
        }
      `)
			result, ok := registry.ResolveExpression("process", "=")
			assertUnresolved(t, result, ok)
			result, ok = registry.ResolveExpression("process", "message")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
		})
	})

	t.Run("analyze — parse and populate sequence", func(t *testing.T) {
		t.Run("Given valid Apex code, When analyze is called, Then parsing succeeds and returns TypeRegistry", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer getValue() {
            return 42;
          }
        }
      `)
			result, ok := registry.ResolveReturn("getValue")
			assertTypeAndName(t, result, ok, Integer, "Integer")
		})

		t.Run("Given class with multiple methods, When analyze, Then each method has its own isolated variable scope", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void methodA() {
            Boolean flag = true;
          }
          public void methodB() {
            Date today = Date.today();
          }
        }
      `)
			result, ok := registry.ResolveExpression("methodA", "flag")
			assertResolved(t, result, ok, Resolved{Type: Boolean, TypeName: "boolean"})
			result, ok = registry.ResolveExpression("methodB", "today")
			assertResolved(t, result, ok, Resolved{Type: Date, TypeName: "date"})
			result, ok = registry.ResolveExpression("methodA", "today")
			assertUnresolved(t, result, ok)
			result, ok = registry.ResolveExpression("methodB", "flag")
			assertUnresolved(t, result, ok)
		})

		t.Run("Given matchers with populate, When analyze, Then populate is called after all types are collected", func(t *testing.T) {
			collectCalledBeforePopulate := false
			matcher := &fakeMatcher{}
			matcher.onPopulate = func() {
				collectCalledBeforePopulate = len(matcher.collectCalls) > 0
			}
			discover(t, `
        public class TestClass {
          String field;
          public void doWork() {}
        }
      `, matcher)
			if matcher.populateCalls != 1 {
				t.Errorf("Populate was called %d times, want 1", matcher.populateCalls)
			}
			if !collectCalledBeforePopulate {
				t.Error("Populate was called before Collect")
			}
		})
	})

	t.Run("return type classification — startsWith and endsWith branches", func(t *testing.T) {
		t.Run("Given method returning Boolean type, When analyze, Then classifies as BOOLEAN", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Boolean isValid() {
            return true;
          }
        }
      `)
			result, ok := registry.ResolveReturn("isValid")
			assertTypeAndName(t, result, ok, Boolean, "Boolean")
		})

		t.Run("Given method with no elementType (plain return type), When analyze, Then result has no elementType property", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public String getName() {
            return '';
          }
        }
      `)
			result, ok := registry.ResolveReturn("getName")
			assertTypeAndName(t, result, ok, String, "String")
			assertNoElementType(t, result)
		})

		t.Run("Given method returning Integer type, When analyze, Then result has no elementType property", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public Integer count() {
            return 0;
          }
        }
      `)
			result, ok := registry.ResolveReturn("count")
			assertTypeAndName(t, result, ok, Integer, "Integer")
			assertNoElementType(t, result)
		})

		t.Run("Given method returning void type, When analyze, Then result has no elementType property", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public void execute() {}
        }
      `)
			result, _ := registry.ResolveReturn("execute")
			assertNoElementType(t, result)
		})

		t.Run("Given method returning List type, When analyze, Then result has no elementType for plain List", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public List fetch() {
            return null;
          }
        }
      `)
			result, _ := registry.ResolveReturn("fetch")
			assertNoElementType(t, result)
		})
	})

	t.Run("end-to-end integration", func(t *testing.T) {
		t.Run("Given class with fields, parameters, and local variables, When analyze, Then registry resolves all types correctly", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          String label;
          public Integer calculate(Decimal rate) {
            String name = 'test';
            return 0;
          }
        }
      `, &fakeMatcher{})
			result, ok := registry.ResolveReturn("calculate")
			assertTypeAndName(t, result, ok, Integer, "Integer")
			result, ok = registry.ResolveExpression("calculate", "name")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
			result, ok = registry.ResolveExpression("calculate", "rate")
			assertResolved(t, result, ok, Resolved{Type: Decimal, TypeName: "decimal"})
			result, ok = registry.ResolveExpression("calculate", "label")
			assertResolved(t, result, ok, Resolved{Type: String, TypeName: "string"})
		})
	})

	t.Run("method overload handling (H2)", func(t *testing.T) {
		t.Run("Given class with two overloads, Then methodTypeTable stores each under name+arity key AND name-only key points at the first overload", func(t *testing.T) {
			registry := discover(t, `
        public class Overloaded {
          public Integer doWork() { return 0; }
          public String doWork(Integer a, String b) { return ''; }
        }
      `)
			for key, returnType := range map[string]string{"doWork/0": "Integer", "doWork/2": "String", "doWork": "Integer"} {
				if got := registry.methods[key].ReturnType; got != returnType {
					t.Errorf("return type of %q is %q, want %q", key, got, returnType)
				}
			}
		})

		t.Run("Given overload with generic params (depth tracking), Then arity counts top-level commas only", func(t *testing.T) {
			registry := discover(t, `
        public class Generics {
          public void process(Map<String,Integer> data, String label) { }
        }
      `)
			if _, ok := registry.methods["process/2"]; !ok {
				t.Error("no method process/2")
			}
		})

		t.Run("Given a parameter generic nesting two commas, Then arity ignores every comma inside the angle brackets", func(t *testing.T) {
			registry := discover(t, `
        public class Generics {
          public void process(Map<String,Map<Integer,String>> data, String label) { }
        }
      `)
			if _, ok := registry.methods["process/2"]; !ok {
				t.Error("no method process/2")
			}
			if _, ok := registry.methods["process/3"]; ok {
				t.Error("method process/3 is recorded")
			}
		})
	})

	t.Run("elementType is an absent key, not an undefined value", func(t *testing.T) {
		t.Run("Given a plain return type, When analyze, Then the method entry carries no elementType key", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public String getName() { return ''; }
        }
      `)
			methodInfo, ok := registry.methods["getName"]
			if !ok {
				t.Fatal("no method getName")
			}
			if methodInfo.HasElementType {
				t.Errorf("element type %q is present", methodInfo.ElementType)
			}
		})

		t.Run("Given a List return type, When analyze, Then the method entry carries the elementType key", func(t *testing.T) {
			registry := discover(t, `
        public class TestClass {
          public List<Account> getAccounts() { return null; }
        }
      `)
			methodInfo := registry.methods["getAccounts"]
			if !methodInfo.HasElementType {
				t.Error("element type is not present")
			}
			if methodInfo.ElementType != "Account" {
				t.Errorf("element type %q, want %q", methodInfo.ElementType, "Account")
			}
		})
	})
}

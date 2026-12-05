package apextype

import "testing"

// Transcribed from test/unit/type/ApexMethod.test.ts.
func TestDefaultValue(t *testing.T) {
	t.Run("primitive types", func(t *testing.T) {
		cases := []struct {
			apexType Type
			expected string
		}{
			{String, "''"},
			{ID, "''"},
			{Integer, "0"},
			{Long, "0L"},
			{Double, "0.0"},
			{Decimal, "0.0"},
			{Boolean, "false"},
			{Blob, "Blob.valueOf('')"},
		}
		for _, c := range cases {
			t.Run("Given "+string(c.apexType)+" type, When getting default value, Then returns "+c.expected, func(t *testing.T) {
				got, ok := DefaultValue(c.apexType, "")
				if !ok || got != c.expected {
					t.Errorf("DefaultValue(%s) = %q, %v, want %q", c.apexType, got, ok, c.expected)
				}
			})
		}
	})

	t.Run("collection types with typeName", func(t *testing.T) {
		cases := []struct {
			apexType Type
			typeName string
			expected string
		}{
			{List, "List<String>", "new List<String>()"},
			{Set, "Set<Integer>", "new Set<Integer>()"},
			{Map, "Map<String, Integer>", "new Map<String, Integer>()"},
		}
		for _, c := range cases {
			t.Run("Given "+string(c.apexType)+" type with typeName, When getting default value, Then returns new instance", func(t *testing.T) {
				got, ok := DefaultValue(c.apexType, c.typeName)
				if !ok || got != c.expected {
					t.Errorf("DefaultValue(%s, %q) = %q, %v, want %q", c.apexType, c.typeName, got, ok, c.expected)
				}
			})
		}
	})

	t.Run("Given SOBJECT type with typeName, When getting default value, Then returns new instance", func(t *testing.T) {
		got, ok := DefaultValue(SObject, "Account")
		if !ok || got != "new Account()" {
			t.Errorf("DefaultValue = %q, %v, want %q", got, ok, "new Account()")
		}
	})

	// Upstream returns null where DefaultValue reports false.
	none := []struct {
		name     string
		apexType Type
	}{
		{"Given SOBJECT type without typeName, When getting default value, Then returns null", SObject},
		{"Given LIST type without typeName, When getting default value, Then returns null", List},
		{"Given SET type without typeName, When getting default value, Then returns null", Set},
		{"Given MAP type without typeName, When getting default value, Then returns null", Map},
		{"Given unknown type, When getting default value, Then returns null", Type("UNKNOWN_TYPE")},
	}
	for _, c := range none {
		t.Run(c.name, func(t *testing.T) {
			if got, ok := DefaultValue(c.apexType, ""); ok {
				t.Errorf("DefaultValue(%s) = %q, want none", c.apexType, got)
			}
		})
	}

	t.Run("types that return null via default case", func(t *testing.T) {
		for _, apexType := range []Type{Void, Date, DateTime, Time, Object, ApexClass} {
			t.Run("Given "+string(apexType)+" type, When getting default value, Then returns null", func(t *testing.T) {
				if got, ok := DefaultValue(apexType, ""); ok {
					t.Errorf("DefaultValue(%s) = %q, want none", apexType, got)
				}
			})
		}
	})
}

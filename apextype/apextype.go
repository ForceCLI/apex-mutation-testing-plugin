// Package apextype classifies the declared types of an Apex class and
// resolves the type of an expression from the declarations of the class.
// It is a port of src/type/ApexMethod.ts and src/type/TypeRegistry.ts of
// apex-mutation-testing 1.8.0.
package apextype

import "strings"

// Type is the class of an Apex type as the mutators use it.
type Type string

const (
	Void     Type = "VOID"
	Boolean  Type = "BOOLEAN"
	Integer  Type = "INTEGER"
	Long     Type = "LONG"
	Double   Type = "DOUBLE"
	Date     Type = "DATE"
	DateTime Type = "DATETIME"
	Time     Type = "TIME"
	Decimal  Type = "DECIMAL"
	String   Type = "STRING"
	ID       Type = "ID"
	Blob     Type = "BLOB"
	List     Type = "LIST"
	Set      Type = "SET"
	Map      Type = "MAP"
	SObject  Type = "SOBJECT"
	Object   Type = "OBJECT"
	// ApexClass includes interfaces and enums.  Classify never returns it.
	ApexClass Type = "APEX_CLASS"
)

// DefaultValue returns the Apex text of the default value of a type, and
// false when the type has none.  typeName is used for collections and
// sObjects, which have no default without it.
func DefaultValue(apexType Type, typeName string) (string, bool) {
	switch apexType {
	case String, ID:
		return "''", true
	case Integer:
		return "0", true
	case Long:
		return "0L", true
	case Double, Decimal:
		return "0.0", true
	case Boolean:
		return "false", true
	case Blob:
		return "Blob.valueOf('')", true
	case List, Set, Map, SObject:
		if typeName == "" {
			return "", false
		}
		return "new " + typeName + "()", true
	}
	return "", false
}

// Method is a method declaration of the class.
type Method struct {
	ReturnType string
	StartLine  int
	EndLine    int
	Type       Type
	// ElementType is the text between the angle brackets of a collection
	// return type, or the element type of an array.
	ElementType    string
	HasElementType bool
}

// Matcher recognizes the names of types the class depends on.
type Matcher interface {
	Matches(typeName string) bool
	// Collect records typeName when the matcher recognizes it.
	Collect(typeName string)
	// Populate loads what the matcher needs about the collected types.
	Populate() error
	// FieldType returns the type of a field of an object type.
	FieldType(objectType, fieldName string) (Type, bool)
}

var primitiveTypes = map[string]Type{
	"void":     Void,
	"boolean":  Boolean,
	"integer":  Integer,
	"long":     Long,
	"double":   Double,
	"decimal":  Decimal,
	"string":   String,
	"id":       ID,
	"blob":     Blob,
	"date":     Date,
	"datetime": DateTime,
	"time":     Time,
	"sobject":  SObject,
	"object":   Object,
}

var typeNames = map[Type]string{
	Void:      "void",
	Boolean:   "Boolean",
	Integer:   "Integer",
	Long:      "Long",
	Double:    "Double",
	Decimal:   "Decimal",
	String:    "String",
	ID:        "ID",
	Blob:      "Blob",
	Date:      "Date",
	DateTime:  "DateTime",
	Time:      "Time",
	SObject:   "SObject",
	Object:    "Object",
	List:      "List",
	Set:       "Set",
	Map:       "Map",
	ApexClass: "Object",
}

// Classify returns the class of a type name.  A name no rule and no
// matcher recognizes is Void.
func Classify(typeName string, matchers []Matcher) Type {
	lower := strings.ToLower(typeName)
	if primitive, ok := primitiveTypes[lower]; ok {
		return primitive
	}
	if strings.HasPrefix(lower, "list<") || strings.HasSuffix(typeName, "[]") {
		return List
	}
	if strings.HasPrefix(lower, "set<") {
		return Set
	}
	if strings.HasPrefix(lower, "map<") {
		return Map
	}
	for _, matcher := range matchers {
		if matcher.Matches(typeName) {
			return Object
		}
	}
	return Void
}

func isNumeric(apexType Type) bool {
	return apexType == Integer || apexType == Long || apexType == Double || apexType == Decimal
}

// Resolved is the type of an expression.
type Resolved struct {
	Type           Type
	TypeName       string
	ElementType    string
	HasElementType bool
}

// Registry holds the declarations of one class.
type Registry struct {
	methods map[string]Method
	// scopes maps a method name to its variables and their lower-cased
	// type names.
	scopes   map[string]map[string]string
	fields   map[string]string
	matchers []Matcher
}

// NewRegistry returns a registry over the declarations of a class.
// methods is keyed by method name and by "name/arity".
func NewRegistry(methods map[string]Method, scopes map[string]map[string]string, fields map[string]string, matchers []Matcher) *Registry {
	return &Registry{methods: methods, scopes: scopes, fields: fields, matchers: matchers}
}

// IsNumericOperand reports whether an operand may be numeric.  An operand
// whose type is unknown counts as numeric.
func (r *Registry) IsNumericOperand(methodName, expression string) bool {
	if strings.Contains(expression, "'") {
		return false
	}
	resolved, ok := r.ResolveExpression(methodName, expression)
	if !ok {
		return true
	}
	return isNumeric(resolved.Type)
}

// IsNumericReturn reports whether a method returns a numeric type.
func (r *Registry) IsNumericReturn(methodName string) bool {
	resolved, ok := r.ResolveReturn(methodName)
	return ok && isNumeric(resolved.Type)
}

// ResolveReturn returns the return type of a method of the class.
func (r *Registry) ResolveReturn(methodName string) (Resolved, bool) {
	method, ok := r.methods[methodName]
	if !ok {
		return Resolved{}, false
	}
	return Resolved{Type: method.Type, TypeName: method.ReturnType, ElementType: method.ElementType, HasElementType: method.HasElementType}, true
}

// ResolveExpression returns the type of an expression inside a method: the
// return type of a call of a method of the class, the type of a field of
// an object variable, or the type of a variable.
func (r *Registry) ResolveExpression(methodName, expression string) (Resolved, bool) {
	if index := strings.Index(expression, "("); index >= 0 {
		return r.ResolveReturn(expression[:index])
	}
	if index := strings.Index(expression, "."); index >= 0 {
		return r.resolveDotted(methodName, expression[:index], expression[index+1:])
	}
	typeName, ok := r.variableType(methodName, expression)
	if !ok {
		return Resolved{}, false
	}
	return Resolved{Type: Classify(typeName, r.matchers), TypeName: typeName}, true
}

func (r *Registry) resolveDotted(methodName, rootVariable, fieldName string) (Resolved, bool) {
	rootType, ok := r.variableType(methodName, rootVariable)
	if !ok {
		return Resolved{}, false
	}
	for _, matcher := range r.matchers {
		if fieldType, ok := matcher.FieldType(rootType, fieldName); ok {
			name, known := typeNames[fieldType]
			if !known {
				name = rootType
			}
			return Resolved{Type: fieldType, TypeName: name}, true
		}
	}
	return Resolved{}, false
}

// variableType returns the type name of a variable of the method, or of a
// field of the class.  An empty type name counts as unknown.
func (r *Registry) variableType(methodName, name string) (string, bool) {
	if scopeType := r.scopes[methodName][name]; scopeType != "" {
		return scopeType, true
	}
	if fieldType := r.fields[name]; fieldType != "" {
		return fieldType, true
	}
	return "", false
}

package org

import (
	"fmt"
	"strings"
	"sync"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

// SourceProvider reads classes and test suites from the org.
type SourceProvider struct {
	repository *ClassRepository
	conn       sfapi.Conn
}

func NewSourceProvider(repository *ClassRepository, conn sfapi.Conn) *SourceProvider {
	return &SourceProvider{repository: repository, conn: conn}
}

func (p *SourceProvider) ClassExists(name string) (bool, error) {
	record, err := p.repository.Read(name, "Id")
	return record != nil, err
}

func (p *SourceProvider) ReadClass(name string) (service.ApexClass, error) {
	record, err := p.repository.Read(name)
	if err != nil {
		return service.ApexClass{}, err
	}
	return service.ApexClass{ID: text(record, "Id"), Body: text(record, "Body")}, nil
}

func (p *SourceProvider) ListDependencies(apexClass service.ApexClass) (service.TypeDependencies, error) {
	dependencies, err := p.repository.Dependencies(apexClass.ID)
	if err != nil {
		return service.TypeDependencies{}, err
	}
	ofType := func(componentType string) []string {
		names := []string{}
		for _, dependency := range dependencies {
			if dependency.RefMetadataComponentType == componentType {
				names = append(names, dependency.RefMetadataComponentName)
			}
		}
		return names
	}
	return service.TypeDependencies{
		ApexClasses: ofType("ApexClass"),
		SObjects:    append(ofType("StandardEntity"), ofType("CustomObject")...),
	}, nil
}

// AssessPerimeter returns the test classes that are not in the org or
// exist only in a namespace.  Names are compared without regard to case.
func (p *SourceProvider) AssessPerimeter(names []string) ([]service.SkippedTestClass, error) {
	identities, err := p.repository.ReadIdentities(names)
	if err != nil {
		return nil, err
	}
	known, accessible := map[string]bool{}, map[string]bool{}
	for _, identity := range identities {
		lower := strings.ToLower(identity.Name)
		known[lower] = true
		if identity.NamespacePrefix == "" {
			accessible[lower] = true
		}
	}
	skipped := []service.SkippedTestClass{}
	for _, name := range names {
		lower := strings.ToLower(name)
		if accessible[lower] {
			continue
		}
		reason := service.ReasonNotFound
		if known[lower] {
			reason = service.ReasonNotAccessible
		}
		skipped = append(skipped, service.SkippedTestClass{ClassName: name, Reason: reason})
	}
	return skipped, nil
}

func (p *SourceProvider) ReadTestSuiteMembers(suiteNames []string) ([]service.TestSuiteMember, error) {
	records, err := p.conn.ToolingQuery(fmt.Sprintf("SELECT ApexTestSuite.TestSuiteName, ApexClass.Name FROM TestSuiteMembership WHERE ApexTestSuite.TestSuiteName IN (%s) ORDER BY ApexClass.Name", quoteList(suiteNames)))
	if err != nil {
		return nil, err
	}
	members := make([]service.TestSuiteMember, len(records))
	for index, record := range records {
		suite, _ := record["ApexTestSuite"].(map[string]any)
		class, _ := record["ApexClass"].(map[string]any)
		members[index] = service.TestSuiteMember{SuiteName: text(suite, "TestSuiteName"), ClassName: text(class, "Name")}
	}
	return members, nil
}

func (p *SourceProvider) ReadExistingTestSuiteNames(suiteNames []string) ([]string, error) {
	records, err := p.conn.ToolingQuery(fmt.Sprintf("SELECT TestSuiteName FROM ApexTestSuite WHERE TestSuiteName IN (%s)", quoteList(suiteNames)))
	if err != nil {
		return nil, err
	}
	names := make([]string, len(records))
	for index, record := range records {
		names[index] = text(record, "TestSuiteName")
	}
	return names, nil
}

var describeFieldTypes = map[string]apextype.Type{
	"int":             apextype.Integer,
	"double":          apextype.Double,
	"currency":        apextype.Decimal,
	"percent":         apextype.Double,
	"date":            apextype.Date,
	"datetime":        apextype.DateTime,
	"boolean":         apextype.Boolean,
	"id":              apextype.ID,
	"reference":       apextype.ID,
	"string":          apextype.String,
	"textarea":        apextype.String,
	"email":           apextype.String,
	"phone":           apextype.String,
	"url":             apextype.String,
	"picklist":        apextype.String,
	"multipicklist":   apextype.String,
	"encryptedstring": apextype.String,
}

const maxConcurrentDescribeCalls = 25

// SchemaProvider reads the field types of sObjects from describe calls.
type SchemaProvider struct {
	conn       sfapi.Conn
	mutex      sync.Mutex
	fieldTypes map[string]map[string]apextype.Type
}

func NewSchemaProvider(conn sfapi.Conn) *SchemaProvider {
	return &SchemaProvider{conn: conn, fieldTypes: map[string]map[string]apextype.Type{}}
}

// Describe reads the fields of each sObject, with at most 25 calls in
// progress.  An sObject whose describe fails is left unknown.
func (p *SchemaProvider) Describe(names []string) error {
	return forEachLimited(len(names), maxConcurrentDescribeCalls, func(index int) error {
		result, err := p.conn.Describe(names[index])
		if err != nil {
			return nil
		}
		fields := map[string]apextype.Type{}
		for _, field := range result.Fields {
			fieldType, ok := describeFieldTypes[field.Type]
			if !ok {
				fieldType = apextype.Object
			}
			fields[strings.ToLower(field.Name)] = fieldType
		}
		p.mutex.Lock()
		p.fieldTypes[strings.ToLower(names[index])] = fields
		p.mutex.Unlock()
		return nil
	})
}

func (p *SchemaProvider) FieldType(typeName, fieldPath string) (apextype.Type, bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	fieldType, ok := p.fieldTypes[strings.ToLower(typeName)][strings.ToLower(fieldPath)]
	return fieldType, ok
}

package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

// MutatorFilter names the mutators to use.  Include is used when it is not
// nil, Exclude otherwise.
type MutatorFilter struct {
	Include []string
	Exclude []string
}

// MutantGenerator finds the mutations of a class and applies them to its
// source.
type MutantGenerator struct {
	// Warn receives a warning about a filter name that is no mutator.  It
	// may be nil.
	Warn func(message string)
}

// Compute returns the mutations of a class on the covered lines.  parsed
// is the parse of source; it is parsed when nil.
func (g *MutantGenerator) Compute(source string, coveredLines map[int]bool, registry *apextype.Registry, filter *MutatorFilter, skipPatterns []mutator.SkipPattern, allowedLines map[int]bool, parsed *mutator.Parsed) ([]*mutator.Mutation, *mutator.Parsed, error) {
	if parsed == nil {
		parsed = mutator.Parse(source)
	}
	entries, err := g.filterRegistry(filter)
	if err != nil {
		return nil, nil, err
	}
	mutators := make([]mutator.Mutator, len(entries))
	for index, entry := range entries {
		mutators[index] = entry.New(registry)
	}
	listener := mutator.NewListener(mutators, coveredLines, skipPatterns, allowedLines, source)
	return listener.Walk(parsed.Tree), parsed, nil
}

func (g *MutantGenerator) filterRegistry(filter *MutatorFilter) ([]mutator.Entry, error) {
	if filter == nil {
		return mutator.Registry, nil
	}
	names := filter.Include
	if names == nil {
		names = filter.Exclude
	}
	var requested []string
	requestedSet := map[string]bool{}
	for _, name := range names {
		lower := strings.ToLower(name)
		if !requestedSet[lower] {
			requestedSet[lower] = true
			requested = append(requested, lower)
		}
	}
	if len(requested) == 0 {
		return mutator.Registry, nil
	}
	known := map[string]bool{}
	for _, entry := range mutator.Registry {
		known[strings.ToLower(entry.Name)] = true
	}
	for _, name := range requested {
		if !known[name] && g.Warn != nil {
			g.Warn(fmt.Sprintf("Unknown mutator name: '%s' — skipping", name))
		}
	}
	isInclude := filter.Include != nil
	var filtered []mutator.Entry
	for _, entry := range mutator.Registry {
		if requestedSet[strings.ToLower(entry.Name)] == isInclude {
			filtered = append(filtered, entry)
		}
	}
	if len(filtered) == 0 {
		return nil, errors.New("All mutators have been excluded by configuration")
	}
	return filtered, nil
}

// MutateMany returns the source with the mutations applied.  Whitespace
// and comments outside the replaced tokens are kept.  The token ranges of
// the mutations must not overlap.
func (g *MutantGenerator) MutateMany(mutations []*mutator.Mutation, tokens *antlr.CommonTokenStream) (string, error) {
	if len(mutations) > 1 {
		sorted := append([]*mutator.Mutation{}, mutations...)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].Start.GetTokenIndex() < sorted[j].Start.GetTokenIndex()
		})
		for index := 1; index < len(sorted); index++ {
			previousEnd := sorted[index-1].End.GetTokenIndex()
			start := sorted[index].Start.GetTokenIndex()
			if start <= previousEnd {
				return "", fmt.Errorf("mutateMany: overlapping token ranges (token %d ≤ %d)", start, previousEnd)
			}
		}
	}
	rewriter := antlr.NewTokenStreamRewriter(tokens)
	for _, mutation := range mutations {
		rewriter.ReplaceDefault(mutation.Start.GetTokenIndex(), mutation.End.GetTokenIndex(), mutation.Replacement)
	}
	return rewriter.GetTextDefault(), nil
}

// MutationPosition returns the source range of a mutation: the position of
// its first token and the position after its last token.
func MutationPosition(mutation *mutator.Mutation) (Location, error) {
	start, end := mutation.Start, mutation.End
	if start == nil || end == nil {
		return Location{}, fmt.Errorf("Failed to calculate position for mutation: %s", mutation.Name)
	}
	line, column := end.GetLine(), end.GetColumn()+1
	for _, character := range end.GetText() {
		if character == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return Location{
		Start: Position{Line: start.GetLine(), Column: start.GetColumn() + 1},
		End:   Position{Line: line, Column: column},
	}, nil
}

// MutationOriginalText returns the source text a mutation replaces.  Token
// offsets count characters, so the source is indexed by character.
func MutationOriginalText(mutation *mutator.Mutation, source string) (string, error) {
	if mutation.Start == nil || mutation.End == nil || source == "" {
		return "", fmt.Errorf("Failed to extract original text for mutation: %s", mutation.Name)
	}
	characters := []rune(source)
	from, to := mutation.Start.GetStart(), mutation.End.GetStop()+1
	if from < 0 {
		from = 0
	}
	if to > len(characters) {
		to = len(characters)
	}
	if from > to {
		return "", nil
	}
	return string(characters[from:to]), nil
}

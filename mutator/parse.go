package mutator

import (
	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// Parsed is the parse tree of an Apex class and the tokens it was built
// from, including the whitespace and comment tokens.
type Parsed struct {
	Tree   antlr.ParserRuleContext
	Tokens *antlr.CommonTokenStream
}

type bailStrategy struct {
	*antlr.DefaultErrorStrategy
}

type bailed struct{}

func (b *bailStrategy) Recover(antlr.Parser, antlr.RecognitionException) { panic(bailed{}) }

func (b *bailStrategy) RecoverInline(antlr.Parser) antlr.Token { panic(bailed{}) }

func (b *bailStrategy) Sync(antlr.Parser) {}

// Parse parses the source of a class or trigger.  A source with syntax
// errors still yields a tree: the parser recovers from each error, as the
// parser upstream uses does.
func Parse(source string) *Parsed {
	lexer, release := parser.NewApexLexerWithPrivateATN(antlr.NewInputStream(source))
	defer release()
	lexer.RemoveErrorListeners()
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	stream.Seek(0)
	engine, releaseEngine := parser.AcquireParserEngine()
	defer releaseEngine()
	// SLL prediction parses every valid class much faster.  When it
	// reports an error the source is parsed again with LL prediction and
	// error recovery.
	if tree, ok := parseSLL(engine, stream); ok {
		return &Parsed{Tree: tree, Tokens: stream}
	}
	stream.Seek(0)
	p := engine.NewApexParser(stream)
	p.RemoveErrorListeners()
	return &Parsed{Tree: p.CompilationUnit(), Tokens: stream}
}

func parseSLL(engine *parser.ParserEngine, stream *antlr.CommonTokenStream) (tree antlr.ParserRuleContext, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isBail := r.(bailed); !isBail {
				panic(r)
			}
			tree, ok = nil, false
		}
	}()
	p := engine.NewApexParser(stream)
	p.RemoveErrorListeners()
	p.SetErrorHandler(&bailStrategy{DefaultErrorStrategy: antlr.NewDefaultErrorStrategy()})
	p.GetInterpreter().SetPredictionMode(antlr.PredictionModeSLL)
	return p.CompilationUnit(), true
}

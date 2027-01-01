package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

const marker = "// uncovered: "

type span struct{ from, to place }

func (s span) has(piece block) bool { return !piece.from.before(s.from) && !s.to.before(piece.to) }

// source is a file with the reasons of its author.
type source struct {
	reasons map[int]bool // by line
	used    map[int]bool
	passes  []span       // branches that only hand on an error
	wholes  map[int]span // functions with one reason for all of it, by the line of the reason
}

func parseSource(name string, text []byte) (*source, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, text, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	spanOf := func(node ast.Node) span {
		from, to := set.Position(node.Pos()), set.Position(node.End())
		return span{place{from.Line, from.Column}, place{to.Line, to.Column}}
	}
	code := &source{reasons: map[int]bool{}, used: map[int]bool{}, wholes: map[int]span{}}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, marker) {
				code.reasons[spanOf(comment).from.line] = true
			}
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			if node.Doc != nil {
				for _, comment := range node.Doc.List {
					if line := spanOf(comment).from.line; code.reasons[line] {
						code.wholes[line] = spanOf(node)
					}
				}
			}
		case *ast.IfStmt:
			if failed(node.Cond) && handsOn(node.Body) {
				code.passes = append(code.passes, spanOf(node.Body))
			}
		}
		return true
	})
	return code, nil
}

// failed is true for conditions such as "err != nil".
func failed(condition ast.Expr) bool {
	compare, ok := condition.(*ast.BinaryExpr)
	return ok && compare.Op == token.NEQ && isError(compare.X) && isName(compare.Y, "nil")
}

// handsOn is true if the branch does nothing but return the error.
func handsOn(body *ast.BlockStmt) bool {
	if len(body.List) == 2 && answers(body.List[0]) {
		body = &ast.BlockStmt{List: body.List[1:]}
	}
	if len(body.List) != 1 {
		return false
	}
	back, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(back.Results) == 0 {
		return ok
	}
	for _, value := range back.Results[:len(back.Results)-1] {
		if _, isCall := value.(*ast.CallExpr); isCall {
			return false
		}
	}
	return givesError(back.Results[len(back.Results)-1])
}

// answers is true for "reply(w, nil, err)": the page gets the error.
func answers(statement ast.Stmt) bool {
	line, ok := statement.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := line.X.(*ast.CallExpr)
	return ok && isName(call.Fun, "reply") && isError(call.Args[len(call.Args)-1])
}

// givesError is true for the error, and for the error with more words.
func givesError(value ast.Expr) bool {
	call, ok := value.(*ast.CallExpr)
	if !ok {
		return isError(value)
	}
	name, ok := call.Fun.(*ast.SelectorExpr)
	return ok && isName(name.X, "fmt") && name.Sel.Name == "Errorf" && isError(call.Args[len(call.Args)-1])
}

func isError(value ast.Expr) bool {
	name, ok := value.(*ast.Ident)
	return ok && (name.Name == "err" || strings.HasSuffix(name.Name, "Err"))
}

func isName(value ast.Expr, text string) bool {
	name, ok := value.(*ast.Ident)
	return ok && name.Name == text
}

func (s *source) passesOn(piece block) bool {
	for _, branch := range s.passes {
		if branch.has(piece) {
			return true
		}
	}
	return false
}

// explains looks for a reason on the line, above it, or above the function.
func (s *source) explains(piece block) bool {
	for _, line := range []int{piece.from.line, piece.from.line - 1} {
		if s.reasons[line] {
			s.used[line] = true
			return true
		}
	}
	for line, whole := range s.wholes {
		if whole.has(piece) {
			s.used[line] = true
			return true
		}
	}
	return false
}

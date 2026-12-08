package ast

import "github.com/microsoft/TypeScript/tsc/internal/ast"

type Node = ast.Node
type Diagnostic = ast.Diagnostic
type SourceFile = ast.SourceFile
type Kind = ast.Kind

const (
	KindAccessorKeyword               = ast.KindAccessorKeyword
	KindArrayBindingPattern           = ast.KindArrayBindingPattern
	KindArrowFunction                 = ast.KindArrowFunction
	KindAsExpression                  = ast.KindAsExpression
	KindBigIntLiteral                 = ast.KindBigIntLiteral
	KindBindingElement                = ast.KindBindingElement
	KindClassDeclaration              = ast.KindClassDeclaration
	KindClassExpression               = ast.KindClassExpression
	KindClassStaticBlockDeclaration   = ast.KindClassStaticBlockDeclaration
	KindConstructor                   = ast.KindConstructor
	KindDeclareKeyword                = ast.KindDeclareKeyword
	KindDecorator                     = ast.KindDecorator
	KindDefaultKeyword                = ast.KindDefaultKeyword
	KindEndOfFile                     = ast.KindEndOfFile
	KindEnumDeclaration               = ast.KindEnumDeclaration
	KindEnumMember                    = ast.KindEnumMember
	KindExportAssignment              = ast.KindExportAssignment
	KindExportDeclaration             = ast.KindExportDeclaration
	KindExportKeyword                 = ast.KindExportKeyword
	KindFalseKeyword                  = ast.KindFalseKeyword
	KindFunctionDeclaration           = ast.KindFunctionDeclaration
	KindFunctionExpression            = ast.KindFunctionExpression
	KindGetAccessor                   = ast.KindGetAccessor
	KindIdentifier                    = ast.KindIdentifier
	KindInterfaceDeclaration          = ast.KindInterfaceDeclaration
	KindJsxText                       = ast.KindJsxText
	KindMappedType                    = ast.KindMappedType
	KindMethodDeclaration             = ast.KindMethodDeclaration
	KindMethodSignature               = ast.KindMethodSignature
	KindMinusToken                    = ast.KindMinusToken
	KindNamedExports                  = ast.KindNamedExports
	KindNoSubstitutionTemplateLiteral = ast.KindNoSubstitutionTemplateLiteral
	KindNullKeyword                   = ast.KindNullKeyword
	KindNumericLiteral                = ast.KindNumericLiteral
	KindObjectBindingPattern          = ast.KindObjectBindingPattern
	KindOverrideKeyword               = ast.KindOverrideKeyword
	KindPlusToken                     = ast.KindPlusToken
	KindPrefixUnaryExpression         = ast.KindPrefixUnaryExpression
	KindPrivateIdentifier             = ast.KindPrivateIdentifier
	KindPrivateKeyword                = ast.KindPrivateKeyword
	KindPropertyDeclaration           = ast.KindPropertyDeclaration
	KindPropertySignature             = ast.KindPropertySignature
	KindProtectedKeyword              = ast.KindProtectedKeyword
	KindPublicKeyword                 = ast.KindPublicKeyword
	KindReadonlyKeyword               = ast.KindReadonlyKeyword
	KindRegularExpressionLiteral      = ast.KindRegularExpressionLiteral
	KindSatisfiesExpression           = ast.KindSatisfiesExpression
	KindSetAccessor                   = ast.KindSetAccessor
	KindStringLiteral                 = ast.KindStringLiteral
	KindTemplateExpression            = ast.KindTemplateExpression
	KindTemplateLiteralType           = ast.KindTemplateLiteralType
	KindTrueKeyword                   = ast.KindTrueKeyword
	KindTypeAliasDeclaration          = ast.KindTypeAliasDeclaration
	KindTypeLiteral                   = ast.KindTypeLiteral
	KindUnknown                       = ast.KindUnknown
	KindVariableDeclarationList       = ast.KindVariableDeclarationList
	KindVariableStatement             = ast.KindVariableStatement
	NodeFlagsAwaitUsing               = ast.NodeFlagsAwaitUsing
	NodeFlagsBlockScoped              = ast.NodeFlagsBlockScoped
	NodeFlagsConst                    = ast.NodeFlagsConst
	NodeFlagsLet                      = ast.NodeFlagsLet
	NodeFlagsReparsed                 = ast.NodeFlagsReparsed
	NodeFlagsUsing                    = ast.NodeFlagsUsing
)

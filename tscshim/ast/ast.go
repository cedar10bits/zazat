package ast

import "github.com/microsoft/TypeScript/tsc/internal/ast"

type Node = ast.Node
type Diagnostic = ast.Diagnostic
type SourceFile = ast.SourceFile
type Kind = ast.Kind
type JSDeclarationKind = ast.JSDeclarationKind

const (
	JSDeclarationKindExportsProperty  = ast.JSDeclarationKindExportsProperty
	JSDeclarationKindModuleExports    = ast.JSDeclarationKindModuleExports
	JSDeclarationKindProperty         = ast.JSDeclarationKindProperty
	KindAccessorKeyword               = ast.KindAccessorKeyword
	KindArrayBindingPattern           = ast.KindArrayBindingPattern
	KindArrowFunction                 = ast.KindArrowFunction
	KindAsExpression                  = ast.KindAsExpression
	KindBigIntLiteral                 = ast.KindBigIntLiteral
	KindBinaryExpression              = ast.KindBinaryExpression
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
	KindEqualsToken                   = ast.KindEqualsToken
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
	KindObjectLiteralExpression       = ast.KindObjectLiteralExpression
	KindOverrideKeyword               = ast.KindOverrideKeyword
	KindParenthesizedExpression       = ast.KindParenthesizedExpression
	KindPlusToken                     = ast.KindPlusToken
	KindPrefixUnaryExpression         = ast.KindPrefixUnaryExpression
	KindPrivateIdentifier             = ast.KindPrivateIdentifier
	KindPrivateKeyword                = ast.KindPrivateKeyword
	KindPropertyAccessExpression      = ast.KindPropertyAccessExpression
	KindPropertyAssignment            = ast.KindPropertyAssignment
	KindPropertyDeclaration           = ast.KindPropertyDeclaration
	KindPropertySignature             = ast.KindPropertySignature
	KindProtectedKeyword              = ast.KindProtectedKeyword
	KindPublicKeyword                 = ast.KindPublicKeyword
	KindReadonlyKeyword               = ast.KindReadonlyKeyword
	KindRegularExpressionLiteral      = ast.KindRegularExpressionLiteral
	KindSatisfiesExpression           = ast.KindSatisfiesExpression
	KindSetAccessor                   = ast.KindSetAccessor
	KindShorthandPropertyAssignment   = ast.KindShorthandPropertyAssignment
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

func GetAssignmentDeclarationKind(n *Node) JSDeclarationKind {
	return ast.GetAssignmentDeclarationKind(n)
}
func IsPrototypeAccess(n *Node) bool { return ast.IsPrototypeAccess(n) }
func IsVoidZero(n *Node) bool        { return ast.IsVoidZero(n) }

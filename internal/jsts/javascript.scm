(export_statement declaration: (_) @inner) @outer
(lexical_declaration (variable_declarator) @inner) @outer
(variable_declaration (variable_declarator) @inner) @outer
(program (export_statement !source (export_clause (export_specifier name: (identifier) @export.name))))
(program (export_statement value: (identifier) @export.name))

(function_declaration name: (identifier) @name) @definition.function
(generator_function_declaration name: (identifier) @name) @definition.function
(lexical_declaration kind: "const" (variable_declarator name: (identifier) @name value: [(arrow_function) (function_expression) (generator_function)]) @definition.function)
(lexical_declaration kind: "const" (variable_declarator) @definition.constant)
(lexical_declaration kind: "let" (variable_declarator) @definition.variable)
(variable_declaration (variable_declarator) @definition.variable)

(class_declaration name: (identifier) @name) @definition.type

(class_body (method_definition name: [(property_identifier) (private_property_identifier)] @name) @definition.method)
(class_body (field_definition property: [(property_identifier) (private_property_identifier)] @name value: [(arrow_function) (function_expression)]) @definition.method)
(class_body (field_definition property: [(property_identifier) (private_property_identifier)] @name) @definition.field)

(function_declaration body: (_) @local)
(generator_function_declaration body: (_) @local)
(function_expression body: (_) @local)
(generator_function body: (_) @local)
(arrow_function body: (_) @local)
(method_definition body: (_) @local)
(class_static_block) @local
(class) @local
(for_statement initializer: (_) @local)

(comment) @comment

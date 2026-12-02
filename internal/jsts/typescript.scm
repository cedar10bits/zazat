(export_statement declaration: (_) @inner) @outer
(ambient_declaration (_) @inner) @outer
(lexical_declaration (variable_declarator) @inner) @outer
(variable_declaration (variable_declarator) @inner) @outer
(program (export_statement !source (export_clause (export_specifier name: (identifier) @export.name))))
(program (export_statement value: (identifier) @export.name))
(program (export_statement "=" (identifier) @export.name))

(function_declaration name: (identifier) @name) @definition.function
(generator_function_declaration name: (identifier) @name) @definition.function
(function_signature name: (identifier) @name) @definition.function
(lexical_declaration kind: "const" (variable_declarator name: (identifier) @name value: [(arrow_function) (function_expression) (generator_function)]) @definition.function)
(lexical_declaration kind: "const" (variable_declarator) @definition.constant)
(lexical_declaration kind: "let" (variable_declarator) @definition.variable)
(variable_declaration (variable_declarator) @definition.variable)

(class_declaration name: (type_identifier) @name) @definition.type
(abstract_class_declaration name: (type_identifier) @name) @definition.type
(interface_declaration name: (type_identifier) @name) @definition.type
(type_alias_declaration name: (type_identifier) @name) @definition.type
(enum_declaration name: (identifier) @name) @definition.type

(class_body (method_definition name: [(property_identifier) (private_property_identifier)] @name) @definition.method)
(class_body (method_signature name: [(property_identifier) (private_property_identifier)] @name) @definition.method)
(class_body (abstract_method_signature name: [(property_identifier) (private_property_identifier)] @name) @definition.method)
(class_body (public_field_definition name: [(property_identifier) (private_property_identifier)] @name value: [(arrow_function) (function_expression)]) @definition.method)
(class_body (public_field_definition name: [(property_identifier) (private_property_identifier)] @name) @definition.field)
(class_body (method_definition name: (property_identifier) @_ctor parameters: (formal_parameters [(required_parameter pattern: (identifier) @name) (optional_parameter pattern: (identifier) @name)] @definition.field)) (#eq? @_ctor "constructor"))
(class_body (decorator) @leading)
(interface_body (property_signature name: [(property_identifier) (private_property_identifier)] @name) @definition.field)
(interface_body (method_signature name: [(property_identifier) (private_property_identifier)] @name) @definition.method)
(enum_body name: (property_identifier) @name @definition.constant)
(enum_body (enum_assignment name: (property_identifier) @name) @definition.constant)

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

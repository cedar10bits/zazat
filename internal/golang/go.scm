(source_file (function_declaration name: (identifier) @name) @definition.function)
(source_file (method_declaration name: (field_identifier) @name) @definition.method)
(source_file (type_declaration [(type_spec name: (_) @name) (type_alias name: (_) @name)] @definition.type) @decl)
(source_file (type_declaration [(type_spec type: (struct_type (field_declaration_list (field_declaration) @definition.field))) (type_alias type: (struct_type (field_declaration_list (field_declaration) @definition.field)))]))
(source_file (type_declaration [(type_spec type: (interface_type (method_elem name: (field_identifier) @name) @definition.method)) (type_alias type: (interface_type (method_elem name: (field_identifier) @name) @definition.method))]))
(source_file (const_declaration (const_spec) @definition.constant) @decl)
(source_file (var_declaration [(var_spec) @definition.variable (var_spec_list (var_spec) @definition.variable)]) @decl)
(comment) @comment

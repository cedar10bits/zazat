(decorated_definition definition: (_) @inner) @outer
(function_definition name: (identifier) @name) @definition.function
(class_definition name: (identifier) @name) @definition.type
(type_alias_statement left: (type [(identifier) @name (generic_type (identifier) @name)])) @definition.type
(expression_statement (assignment) @definition.variable)
(function_definition body: (block) @local)
(comment) @comment
(module (expression_statement (assignment left: (identifier) @_n right: (_) @all.set) (#eq? @_n "__all__")))
(module (expression_statement (augmented_assignment left: (identifier) @_n operator: "+=" right: (_) @all.add) (#eq? @_n "__all__")))

(function_definition body: (block) @docstring.block)
(class_definition body: (block) @docstring.block)

package aim

// OperationUse ties a reusable lowering to its measured source. Costs and
// validation belong to that source alone. They never travel with the rule.
type OperationUse struct {
	Operation    string   `json:"operation"`
	Target       string   `json:"target"`
	Rules        []string `json:"rules"`
	SourceGraph  string   `json:"source_graph"`
	SourceRecipe string   `json:"source_recipe"`
	SourceScope  string   `json:"source_scope"`
}

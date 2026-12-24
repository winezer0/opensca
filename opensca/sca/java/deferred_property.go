package java

// inheritProperty fills a conditionally absent local property from its parent.
// Nodes are copied so cached models and sibling consumers remain independent.
func inheritProperty(local, parent *Property) *Property {
	if local == nil {
		return parent
	}
	if local.conditional == nil {
		return local
	}
	item := *local
	choice := *local.conditional
	choice.Fallback = inheritProperty(choice.Fallback, parent)
	item.conditional = &choice
	return &item
}

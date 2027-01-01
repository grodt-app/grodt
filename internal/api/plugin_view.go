package api

// PluginView is the answer of POST /plugins/{id}/views/{view}: a plugin's view as the server reads it
// (ui.ReadTree in sdk/ui), its nodes in order, for the web app to draw.
type PluginView struct {
	Nodes []PluginNode `json:"nodes"`
}

// PluginNode is one node of a PluginView: a component Type, and its Props as the server answered them.
type PluginNode struct {
	Type  string         `json:"type"`
	Props map[string]any `json:"props"`
}

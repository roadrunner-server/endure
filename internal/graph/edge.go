package graph

// EdgeType classifies dependency edges in the plugin graph.
type EdgeType uint8

const (
	// InitConnection links a dependency to a plugin that requires it in Init.
	InitConnection EdgeType = iota
	// CollectsConnection links a dependency to a plugin that collects it via Collects.
	CollectsConnection
)

type edge struct {
	dest           *Vertex
	connectionType EdgeType
}

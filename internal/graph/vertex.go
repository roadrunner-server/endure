package graph

import (
	"reflect"
)

// Vertex stores a registered plugin and its graph metadata.
type Vertex struct {
	id     reflect.Type
	plugin any
	edges  []edge
	weight uint
	order  int
	active bool
}

// ID returns the concrete reflect.Type key of the vertex.
func (v *Vertex) ID() reflect.Type {
	return v.id
}

// Plugin returns the plugin instance stored in the vertex.
func (v *Vertex) Plugin() any {
	return v.plugin
}

// IsActive reports whether the vertex is still active in the graph.
func (v *Vertex) IsActive() bool {
	return v.active
}

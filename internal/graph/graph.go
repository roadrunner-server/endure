package graph

import (
	"fmt"
	"io"
	"reflect"
	"slices"
)

// Graph stores registered plugin vertices and directed dependency edges.
type Graph struct {
	vertices         map[reflect.Type]*Vertex
	order            []*Vertex
	topologicalOrder []*Vertex
}

// New creates an empty dependency graph.
func New() *Graph {
	return &Graph{
		vertices: make(map[reflect.Type]*Vertex),
	}
}

// Len returns the number of vertices stored in the graph.
func (g *Graph) Len() int {
	return len(g.vertices)
}

// HasVertex reports whether a vertex with the given type key exists.
func (g *Graph) HasVertex(id reflect.Type) bool {
	_, ok := g.vertices[id]
	return ok
}

// AddVertex inserts a new active vertex and returns it.
func (g *Graph) AddVertex(id reflect.Type, plugin any, weight uint) *Vertex {
	v := &Vertex{
		id:     id,
		plugin: plugin,
		weight: weight,
		order:  len(g.order),
		active: true,
	}
	g.vertices[id] = v
	g.order = append(g.order, v)
	return v
}

// VertexByID returns the vertex for the given type key, or nil if absent.
func (g *Graph) VertexByID(id reflect.Type) *Vertex {
	return g.vertices[id]
}

// AddEdge adds a directed dependency edge from srcID to destID if both vertices exist.
func (g *Graph) AddEdge(edgeType EdgeType, srcID, destID reflect.Type) {
	src := g.vertices[srcID]
	dest := g.vertices[destID]
	if src == nil || dest == nil {
		return
	}

	src.edges = append(src.edges, edge{
		dest:           dest,
		connectionType: edgeType,
	})
}

// Vertices returns a copy of all vertices in registration order.
func (g *Graph) Vertices() []*Vertex {
	return slices.Clone(g.order)
}

// TopologicalOrder returns the vertices produced by the latest TopologicalSort call.
func (g *Graph) TopologicalOrder() []*Vertex {
	return g.topologicalOrder
}

// Deactivate marks v as inactive in the graph.
func (g *Graph) Deactivate(v *Vertex) {
	if v != nil {
		v.active = false
	}
}

// ActiveDependents returns the unique active vertices that directly depend on v.
func (g *Graph) ActiveDependents(v *Vertex) []*Vertex {
	return g.activeDependents(v, false)
}

// ActiveInitDependents returns the unique active vertices connected to v by InitConnection edges.
func (g *Graph) ActiveInitDependents(v *Vertex) []*Vertex {
	return g.activeDependents(v, true)
}

func (g *Graph) activeDependents(v *Vertex, initOnly bool) []*Vertex {
	if v == nil || len(v.edges) == 0 {
		return nil
	}

	seen := make(map[*Vertex]struct{}, len(v.edges))
	deps := make([]*Vertex, 0, len(v.edges))
	for _, e := range v.edges {
		if initOnly && e.connectionType != InitConnection {
			continue
		}
		if e.dest == nil || !e.dest.active || e.dest == v {
			continue
		}
		if _, ok := seen[e.dest]; ok {
			continue
		}
		seen[e.dest] = struct{}{}
		deps = append(deps, e.dest)
	}

	return deps
}

// Clean removes all vertices and cached ordering from the graph.
func (g *Graph) Clean() {
	clear(g.vertices)
	g.order = nil
	g.topologicalOrder = nil
}

type edgeKey struct {
	src  reflect.Type
	dest reflect.Type
}

// WriteDot writes the sorted graph in Graphviz DOT format to w.
func (g *Graph) WriteDot(w io.Writer) error {
	if _, err := io.WriteString(w, "digraph endure {\n\trankdir=TB;\n\tgraph [compound=true];\n"); err != nil {
		return err
	}

	seen := make(map[edgeKey]struct{})
	for _, v := range g.topologicalOrder {
		for _, e := range v.edges {
			k := edgeKey{src: v.id, dest: e.dest.id}
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			if _, err := fmt.Fprintf(w, "\t%q -> %q;\n", v.id.String(), e.dest.id.String()); err != nil {
				return err
			}
		}
	}

	_, err := io.WriteString(w, "}\n")
	return err
}

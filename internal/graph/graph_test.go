package graph

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type (
	nodeA struct{}
	nodeB struct{}
	nodeC struct{}
	nodeD struct{}
)

var (
	typeA = reflect.TypeFor[*nodeA]()
	typeB = reflect.TypeFor[*nodeB]()
	typeC = reflect.TypeFor[*nodeC]()
	typeD = reflect.TypeFor[*nodeD]()
)

func vertexIDs(vertices []*Vertex) []reflect.Type {
	ids := make([]reflect.Type, len(vertices))
	for i, v := range vertices {
		ids[i] = v.ID()
	}
	return ids
}

func TestGraphBasicOperations(t *testing.T) {
	t.Parallel()

	g := New()
	if g.Len() != 0 {
		t.Fatalf("expected empty graph, got %d", g.Len())
	}

	pA := &nodeA{}
	vA := g.AddVertex(typeA, pA, 5)
	g.AddVertex(typeB, &nodeB{}, 10)

	if g.Len() != 2 {
		t.Fatalf("expected len 2, got %d", g.Len())
	}
	if !g.HasVertex(typeA) || g.HasVertex(typeC) {
		t.Fatal("unexpected HasVertex result")
	}
	if g.VertexByID(typeA) != vA || vA.Plugin() != pA || vA.Weight() != 5 || !vA.IsActive() {
		t.Fatal("unexpected vertex metadata")
	}
	if g.VertexByID(typeC) != nil {
		t.Fatal("expected nil for missing vertex")
	}

	wantOrder := []reflect.Type{typeA, typeB}
	if got := vertexIDs(g.Vertices()); !slices.Equal(got, wantOrder) {
		t.Fatalf("unexpected registration order: got %v, want %v", got, wantOrder)
	}

	// Ignore missing edge endpoints safely.
	g.AddEdge(InitConnection, typeA, typeC)
	g.AddEdge(InitConnection, typeC, typeA)

	g.Deactivate(vA)
	if vA.IsActive() {
		t.Fatal("expected vertex to be inactive")
	}
	g.Deactivate(nil)

	g.Clean()
	if g.Len() != 0 || len(g.Vertices()) != 0 || len(g.TopologicalOrder()) != 0 {
		t.Fatal("expected clean graph")
	}
}

func TestGraphTopologicalSort(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(g *Graph)
		want  []reflect.Type
	}{
		{
			name: "dependency order overrides higher dependent weight",
			setup: func(g *Graph) {
				g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 50)
				g.AddVertex(typeC, &nodeC{}, 100)
				g.AddEdge(InitConnection, typeA, typeB)
				g.AddEdge(InitConnection, typeB, typeC)
			},
			want: []reflect.Type{typeA, typeB, typeC},
		},
		{
			name: "independent roots sort by weight descending",
			setup: func(g *Graph) {
				g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 100)
				g.AddVertex(typeC, &nodeC{}, 50)
				g.AddVertex(typeD, &nodeD{}, 10)
			},
			want: []reflect.Type{typeB, typeC, typeD, typeA},
		},
		{
			name: "diamond breaks tie by weight descending",
			setup: func(g *Graph) {
				g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 1)
				g.AddVertex(typeC, &nodeC{}, 10)
				g.AddVertex(typeD, &nodeD{}, 1)
				g.AddEdge(InitConnection, typeA, typeB)
				g.AddEdge(InitConnection, typeA, typeC)
				g.AddEdge(InitConnection, typeB, typeD)
				g.AddEdge(InitConnection, typeC, typeD)
			},
			want: []reflect.Type{typeA, typeC, typeB, typeD},
		},
		{
			name: "equal weights break tie by registration order",
			setup: func(g *Graph) {
				g.AddVertex(typeC, &nodeC{}, 5)
				g.AddVertex(typeA, &nodeA{}, 5)
				g.AddVertex(typeB, &nodeB{}, 5)
			},
			want: []reflect.Type{typeC, typeA, typeB},
		},
		{
			name: "all cyclic graph produces empty order",
			setup: func(g *Graph) {
				g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 1)
				g.AddEdge(InitConnection, typeA, typeB)
				g.AddEdge(InitConnection, typeB, typeA)
			},
			want: []reflect.Type{},
		},
		{
			name: "partial cyclic graph keeps acyclic vertices",
			setup: func(g *Graph) {
				g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 1)
				g.AddVertex(typeC, &nodeC{}, 1)
				g.AddVertex(typeD, &nodeD{}, 1)
				g.AddEdge(InitConnection, typeA, typeB)
				g.AddEdge(InitConnection, typeB, typeC)
				g.AddEdge(InitConnection, typeC, typeB)
			},
			want: []reflect.Type{typeA, typeD},
		},
		{
			name: "deactivated predecessor does not block active dependent",
			setup: func(g *Graph) {
				vA := g.AddVertex(typeA, &nodeA{}, 1)
				g.AddVertex(typeB, &nodeB{}, 1)
				g.AddEdge(InitConnection, typeA, typeB)
				g.Deactivate(vA)
			},
			want: []reflect.Type{typeB},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			g := New()
			tc.setup(g)
			g.TopologicalSort()
			first := slices.Clone(vertexIDs(g.TopologicalOrder()))
			if !slices.Equal(first, tc.want) {
				t.Fatalf("unexpected topological order: got %v, want %v", first, tc.want)
			}

			// Sorting a second time must return identical results.
			g.TopologicalSort()
			second := vertexIDs(g.TopologicalOrder())
			if !slices.Equal(second, tc.want) {
				t.Fatalf("repeat topological sort changed order: got %v, want %v", second, tc.want)
			}
		})
	}
}

func TestGraphActiveDependents(t *testing.T) {
	t.Parallel()

	g := New()
	vA := g.AddVertex(typeA, &nodeA{}, 1)
	vB := g.AddVertex(typeB, &nodeB{}, 1)
	g.AddVertex(typeC, &nodeC{}, 1)
	vD := g.AddVertex(typeD, &nodeD{}, 1)

	g.AddEdge(InitConnection, typeA, typeB)
	g.AddEdge(InitConnection, typeA, typeB) // duplicate edge
	g.AddEdge(CollectsConnection, typeA, typeC)
	g.AddEdge(InitConnection, typeA, typeD)
	g.AddEdge(InitConnection, typeA, typeA) // self-edge ignored
	g.Deactivate(vD)

	if got := vertexIDs(g.ActiveDependents(vA)); !slices.Equal(got, []reflect.Type{typeB, typeC}) {
		t.Fatalf("unexpected ActiveDependents: got %v", got)
	}
	if got := vertexIDs(g.ActiveInitDependents(vA)); !slices.Equal(got, []reflect.Type{typeB}) {
		t.Fatalf("unexpected ActiveInitDependents: got %v", got)
	}
	if g.ActiveDependents(nil) != nil || g.ActiveDependents(vB) != nil {
		t.Fatal("expected nil dependents for nil or leaf vertex")
	}
}

func TestGraphWriteDot(t *testing.T) {
	t.Parallel()

	g := New()
	g.AddVertex(typeA, &nodeA{}, 1)
	g.AddVertex(typeB, &nodeB{}, 1)
	g.AddEdge(InitConnection, typeA, typeB)
	g.AddEdge(CollectsConnection, typeA, typeB)
	g.TopologicalSort()

	var buf bytes.Buffer
	if err := g.WriteDot(&buf); err != nil {
		t.Fatalf("WriteDot failed: %v", err)
	}

	out := buf.String()
	wantEdge := "\t\"*graph.nodeA\" -> \"*graph.nodeB\";\n"
	if count := strings.Count(out, wantEdge); count != 1 {
		t.Fatalf("expected edge once, got %d in:\n%s", count, out)
	}
	if !strings.HasPrefix(out, "digraph endure {") || !strings.HasSuffix(out, "}\n") {
		t.Fatalf("unexpected DOT envelope:\n%s", out)
	}
}

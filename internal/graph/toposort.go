package graph

import (
	"container/heap"
)

// TopologicalSort computes the active dependency order using Kahn's algorithm.
// Ties among ready vertices break by highest weight first, then by earliest registration order.
func (g *Graph) TopologicalSort() {
	g.topologicalOrder = g.topologicalOrder[:0]

	indegree := make(map[*Vertex]int, len(g.order))
	for _, v := range g.order {
		if !v.active {
			continue
		}
		if _, ok := indegree[v]; !ok {
			indegree[v] = 0
		}
		for _, e := range v.edges {
			if e.dest.active {
				indegree[e.dest]++
			}
		}
	}

	ready := make(vertexHeap, 0, len(indegree))
	for _, v := range g.order {
		if v.active && indegree[v] == 0 {
			heap.Push(&ready, v)
		}
	}

	for ready.Len() > 0 {
		v := heap.Pop(&ready).(*Vertex)
		g.topologicalOrder = append(g.topologicalOrder, v)

		for _, e := range v.edges {
			if !e.dest.active {
				continue
			}
			indegree[e.dest]--
			if indegree[e.dest] == 0 {
				heap.Push(&ready, e.dest)
			}
		}
	}
}

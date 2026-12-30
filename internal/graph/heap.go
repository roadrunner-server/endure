package graph

// vertexHeap orders vertices by highest weight first, then by earliest registration order.
type vertexHeap []*Vertex

func (h vertexHeap) Len() int {
	return len(h)
}

func (h vertexHeap) Less(i, j int) bool {
	if h[i].weight != h[j].weight {
		return h[i].weight > h[j].weight
	}
	return h[i].order < h[j].order
}

func (h vertexHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *vertexHeap) Push(x any) {
	*h = append(*h, x.(*Vertex))
}

func (h *vertexHeap) Pop() any {
	old := *h
	n := len(old)
	v := old[n-1]
	old[n-1] = nil
	*h = old[:n-1]
	return v
}

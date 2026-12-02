package sandtable

import (
	"fmt"
	"math"
	"sort"
)

const maxDegree = 8

type Graph struct {
	bound [NodeCount][maxDegree]uint8
	count [NodeCount]uint8
}

func (g *Graph) add(a, b int) error {
	if a < 1 || a > NodeCount || b < 1 || b > NodeCount || a == b || g.count[a-1] == maxDegree || g.count[b-1] == maxDegree {
		return fmt.Errorf("invalid sandtable road %d-%d", a, b)
	}
	for _, id := range g.neighbors(uint8(a)) {
		if id == uint8(b) {
			return fmt.Errorf("duplicate sandtable road %d-%d", a, b)
		}
	}
	g.bound[a-1][g.count[a-1]] = uint8(b)
	g.count[a-1]++
	g.bound[b-1][g.count[b-1]] = uint8(a)
	g.count[b-1]++
	return nil
}
func (g *Graph) sort() {
	for i := range g.bound {
		row := g.neighbors(uint8(i + 1))
		sort.Slice(row, func(i, j int) bool { return row[i] < row[j] })
	}
}
func (g *Graph) neighbors(id uint8) []uint8 { return g.bound[id-1][:g.count[id-1]] }

// SupplyReachable uses only fixed-size byte arrays. An independent exile camp can serve as the root.
func (g *Graph) SupplyReachable(base, owner uint8, owners *[NodeCount]uint8) (seen [NodeCount]uint8) {
	if base == 0 || base > NodeCount || owner == 0 || owners == nil {
		return seen
	}
	var queue [NodeCount]uint8
	queue[0] = base
	seen[base-1] = 1
	for read, write := 0, 1; read < write; read++ {
		at := queue[read]
		for _, next := range g.neighbors(at) {
			if seen[next-1] != 0 || owners[next-1] != owner {
				continue
			}
			seen[next-1] = 1
			queue[write] = next
			write++
		}
	}
	return seen
}

func (g *Graph) distance(from, to uint8, limit int) int {
	if from == 0 || to == 0 || from > NodeCount || to > NodeCount || limit < 0 {
		return -1
	}
	if from == to {
		return 0
	}
	var depth [NodeCount]uint8
	var queue [NodeCount]uint8
	queue[0], depth[from-1] = from, 1
	for read, write := 0, 1; read < write; read++ {
		at := queue[read]
		n := int(depth[at-1])
		if n > limit {
			continue
		}
		for _, next := range g.neighbors(at) {
			if depth[next-1] != 0 {
				continue
			}
			if next == to {
				return n
			}
			queue[write] = next
			depth[next-1] = uint8(n + 1)
			write++
		}
	}
	return -1
}

// Travel computes reverse costs followed by lexicographic reconstruction, including a penalty on entering flooded tiles.
func (g *Graph) Travel(from, to uint8, edge *[NodeCount]int, blocked *[NodeCount]bool, grain int64) (Route, error) {
	var out Route
	if from == 0 || from > NodeCount || to == 0 || to > NodeCount || from == to || edge == nil || blocked == nil || blocked[to-1] || grain < 0 {
		return out, ErrInvalid
	}
	var dist [NodeCount]int
	var seen [NodeCount]bool
	for i := range dist {
		dist[i] = math.MaxInt
	}
	dist[to-1] = 0
	for i := 0; i < NodeCount; i++ {
		current := -1
		for j, v := range dist {
			if !seen[j] && v < math.MaxInt && (current < 0 || v < dist[current]) {
				current = j
			}
		}
		if current < 0 {
			break
		}
		if current == int(from)-1 {
			break
		}
		seen[current] = true
		cost := edge[current]
		if cost <= 0 || dist[current] > math.MaxInt-cost {
			return out, ErrInvalid
		}
		proposal := dist[current] + cost
		for _, prev := range g.neighbors(uint8(current + 1)) {
			if !blocked[prev-1] && proposal < dist[prev-1] {
				dist[prev-1] = proposal
			}
		}
	}
	if dist[from-1] == math.MaxInt {
		return out, ErrLocked
	}
	out.Seconds = dist[from-1]
	for current := from; current != to; {
		var next uint8
		for _, candidate := range g.neighbors(current) {
			cost := edge[candidate-1]
			if blocked[candidate-1] || cost <= 0 || dist[candidate-1] > math.MaxInt-cost || dist[candidate-1]+cost != dist[current-1] {
				continue
			}
			next = candidate
			break
		}
		if next == 0 || out.Len == NodeCount {
			return Route{}, ErrConflict
		}
		out.Nodes[out.Len] = next
		out.Len++
		current = next
	}
	if grain > math.MaxInt64/int64(out.Len) {
		return Route{}, ErrInvalid
	}
	out.Grain = grain * int64(out.Len)
	return out, nil
}

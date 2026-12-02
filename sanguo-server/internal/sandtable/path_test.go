package sandtable

import (
	"path/filepath"
	"reflect"
	"testing"
)

func testRules(t testing.TB) *Rules {
	t.Helper()
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestSupplyReachableAlternatePath(t *testing.T) {
	var g Graph
	for _, edge := range [][2]int{{1, 2}, {2, 4}, {1, 3}, {3, 4}, {4, 5}} {
		if err := g.add(edge[0], edge[1]); err != nil {
			t.Fatal(err)
		}
	}
	g.sort()
	var ownership [NodeCount]uint8
	for i := 0; i < 5; i++ {
		ownership[i] = 1
	}
	ownership[1] = 2
	if seen := g.SupplyReachable(1, 1, &ownership); seen[4] != 1 || seen[1] != 0 {
		t.Fatalf("alternate supply route is lost: %v", seen[:5])
	}
	ownership[2] = 2
	if seen := g.SupplyReachable(1, 1, &ownership); seen[4] != 0 || seen[0] != 1 {
		t.Fatalf("captured chokepoint still supplies: %v", seen[:5])
	}
	ownership[0] = 2
	ownership[2] = 1
	if seen := g.SupplyReachable(1, 1, &ownership); seen[4] != 1 {
		t.Fatalf("independent exile camp cannot supply: %v", seen[:5])
	}
}

func TestTravelPrefersTimeThenLexicographicRoad(t *testing.T) {
	var g Graph
	for _, edge := range [][2]int{{1, 3}, {3, 4}, {1, 2}, {2, 4}, {2, 5}, {5, 6}, {6, 4}} {
		if err := g.add(edge[0], edge[1]); err != nil {
			t.Fatal(err)
		}
	}
	g.sort()
	var costs [NodeCount]int
	for i := range costs {
		costs[i] = 45
	}
	var blocked [NodeCount]bool
	cases := []struct {
		name    string
		flood   int
		blocked int
		path    []uint8
		seconds int
		grain   int64
	}{
		{"same time", 0, 0, []uint8{2, 4}, 90, 20},
		{"flooded north detour", 2, 0, []uint8{3, 4}, 90, 20},
		{"north only", 0, 3, []uint8{2, 4}, 90, 20},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			world, closed := costs, blocked
			if tt.flood > 0 {
				world[tt.flood-1] = 129
			}
			if tt.blocked > 0 {
				closed[tt.blocked-1] = true
			}
			got, err := g.Travel(1, 4, &world, &closed, 10)
			if err != nil || got.Seconds != tt.seconds || got.Grain != tt.grain || !reflect.DeepEqual(got.Nodes[:got.Len], tt.path) {
				t.Fatalf("route %+v, %v", got, err)
			}
		})
	}
}

var supplyBenchmarkResult [NodeCount]uint8

func TestSupplyGraphAllocations(t *testing.T) {
	r := testRules(t)
	var owned [NodeCount]uint8
	for i := range owned {
		owned[i] = 1
	}
	if n := testing.AllocsPerRun(100, func() { supplyBenchmarkResult = r.Graph.SupplyReachable(1, 1, &owned) }); n != 0 {
		t.Fatalf("supply BFS allocated %f objects", n)
	}
	for i, visited := range supplyBenchmarkResult {
		if visited != 1 {
			t.Fatalf("map disconnected at %d", i+1)
		}
	}
}

func BenchmarkSupplyReachable(b *testing.B) {
	r := testRules(b)
	var owned [NodeCount]uint8
	for i := range owned {
		owned[i] = 1
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		supplyBenchmarkResult = r.Graph.SupplyReachable(1, 1, &owned)
	}
}

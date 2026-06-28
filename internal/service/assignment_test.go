package service

import "testing"

func TestHungarianMinCost_Square(t *testing.T) {
	cost := [][]float64{
		{4, 2, 8},
		{4, 3, 7},
		{3, 1, 6},
	}
	assign := hungarianMinCost(cost)
	total := 0.0
	for i, j := range assign {
		if j < 0 {
			t.Fatalf("row %d unassigned, expected a full square matching", i)
		}
		total += cost[i][j]
	}
	if total != 12 {
		t.Errorf("got total cost %v, want 12", total)
	}
}

func TestHungarianMinCost_MoreColumnsThanRows(t *testing.T) {
	// 2 orders, 4 riders.
	cost := [][]float64{
		{10, 2, 50, 30},
		{40, 60, 5, 20},
	}
	assign := hungarianMinCost(cost)
	if assign[0] != 1 || assign[1] != 2 {
		t.Fatalf("got assignment %v, want [1 2]", assign)
	}
}

func TestHungarianMinCost_MoreRowsThanColumns(t *testing.T) {
	// 3 orders, 1 rider — only the cheapest order should be matched.
	cost := [][]float64{
		{5},
		{2},
		{9},
	}
	assign := hungarianMinCost(cost)
	if assign[1] != 0 {
		t.Fatalf("expected row 1 (cost 2) to win the single column, got %v", assign)
	}
	if assign[0] != -1 || assign[2] != -1 {
		t.Fatalf("expected rows 0 and 2 to stay unassigned, got %v", assign)
	}
}

func TestHungarianMinCost_UnreachableCells(t *testing.T) {
	const unreachable = 1e9
	cost := [][]float64{
		{1, unreachable},
		{unreachable, 1},
	}
	assign := hungarianMinCost(cost)
	if assign[0] != 0 || assign[1] != 1 {
		t.Fatalf("got assignment %v, want [0 1]", assign)
	}
}

// TestHungarianMinCost_OneRowManyColumns reproduces the exact shape from a
// single order being matched against many idle riders (1 row, many columns)
// — caught a real bug here during manual testing, so locking it in.
func TestHungarianMinCost_OneRowManyColumns(t *testing.T) {
	cost := [][]float64{
		{2328, 1512, -989.81, 759, 2782},
	}
	assign := hungarianMinCost(cost)
	if assign[0] != 2 {
		t.Fatalf("expected row 0 to pick column 2 (cost -989.81, the cheapest), got assignment %v", assign)
	}
}

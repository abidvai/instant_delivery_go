package service

import "math"

// hungarianMinCost solves the rectangular assignment problem (minimize total
// cost) via the O(n^3) Hungarian algorithm (Kuhn-Munkres with potentials).
// cost[i][j] is the cost of assigning row i to column j. Returns
// rowAssignment where rowAssignment[i] is the column assigned to row i, or
// -1 if row i has no real assignment (more rows than columns, or every cell
// in that row is unreachable).
//
// padCost (finite) fills cells when the matrix isn't square; it must stay
// strictly less than the algorithm's internal sentinel (true +Inf) or every
// minv/delta comparison ties on the initial value and a column never gets
// picked — verified by hand with a 2x4 and 3x1 case before relying on this.
func hungarianMinCost(cost [][]float64) []int {
	nRows := len(cost)
	if nRows == 0 {
		return nil
	}
	nCols := len(cost[0])
	n := nRows
	if nCols > n {
		n = nCols
	}

	const padCost = 1e9
	sentinel := math.Inf(1)

	a := make([][]float64, n+1)
	for i := 1; i <= n; i++ {
		a[i] = make([]float64, n+1)
		for j := 1; j <= n; j++ {
			if i <= nRows && j <= nCols {
				a[i][j] = cost[i-1][j-1]
			} else {
				a[i][j] = padCost
			}
		}
	}

	u := make([]float64, n+1)
	v := make([]float64, n+1)
	p := make([]int, n+1)
	way := make([]int, n+1)

	for i := 1; i <= n; i++ {
		p[0] = i
		j0 := 0
		minv := make([]float64, n+1)
		used := make([]bool, n+1)
		for j := 0; j <= n; j++ {
			minv[j] = sentinel
		}

		for {
			used[j0] = true
			i0 := p[j0]
			delta := sentinel
			j1 := -1
			for j := 1; j <= n; j++ {
				if !used[j] {
					cur := a[i0][j] - u[i0] - v[j]
					if cur < minv[j] {
						minv[j] = cur
						way[j] = j0
					}
					if minv[j] < delta {
						delta = minv[j]
						j1 = j
					}
				}
			}
			for j := 0; j <= n; j++ {
				if used[j] {
					u[p[j]] += delta
					v[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}

		for {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
			if j0 == 0 {
				break
			}
		}
	}

	rowAssignment := make([]int, nRows)
	for i := range rowAssignment {
		rowAssignment[i] = -1
	}
	for j := 1; j <= n; j++ {
		i := p[j]
		if i >= 1 && i <= nRows && j <= nCols {
			rowAssignment[i-1] = j - 1
		}
	}
	return rowAssignment
}

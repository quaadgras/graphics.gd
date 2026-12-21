package Browser

import "testing"

// covered counts the cells of a grid that rs cover, and reports whether
// any is covered twice.
func covered(rs []rect, w, h int) (n int, twice bool) {
	grid := make([]int, w*h)
	for _, r := range rs {
		for y := r.y; y < r.y+r.h; y++ {
			for x := r.x; x < r.x+r.w; x++ {
				grid[y*w+x]++
			}
		}
	}
	for _, c := range grid {
		if c > 0 {
			n++
		}
		if c > 1 {
			twice = true
		}
	}
	return n, twice
}

func TestDisjoint(t *testing.T) {
	for _, rs := range [][]rect{
		{{0, 0, 4, 4}, {2, 2, 4, 4}},
		{{1, 1, 3, 3}, {1, 1, 3, 3}},
		{{0, 0, 10, 2}, {4, 0, 2, 10}, {8, 5, 2, 2}},
		{{0, 0, 2, 2}, {5, 5, 2, 2}},
		{{0, 0, 6, 6}, {1, 1, 2, 2}},
	} {
		want, _ := covered(rs, 12, 12)
		out := disjoint(rs)
		got, twice := covered(out, 12, 12)
		if got != want || twice {
			t.Errorf("disjoint(%v) = %v: covers %d cells (want %d), overlaps %v", rs, out, got, want, twice)
		}
	}
}

func TestPassthroughPolygon(t *testing.T) {
	points := passthroughPolygon([]rect{{2, 3, 4, 5}})
	if len(points) != 7 || points[0] != points[6] || points[1].X != 2 || points[1].Y != 3 || points[3].X != 6 || points[3].Y != 8 {
		t.Fatalf("polygon %v", points)
	}
}

func TestParseHits(t *testing.T) {
	rs, all, width := parseHits("980:1,2,3,4,5,6,7,8")
	if all || width != 980 || len(rs) != 2 || rs[1] != (rect{5, 6, 7, 8}) {
		t.Errorf("got %v %v %v", rs, all, width)
	}
	if rs, all, width := parseHits("375:"); all || width != 375 || rs == nil || len(rs) != 0 {
		t.Errorf("empty: got %v %v %v", rs, all, width)
	}
	if _, all, _ := parseHits("400:all"); !all {
		t.Error("all: not all")
	}
	if _, all, _ := parseHits("garbage"); !all {
		t.Error("garbage: not all")
	}
}

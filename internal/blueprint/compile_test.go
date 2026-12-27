package blueprint

import (
	"encoding/json"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
)

func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	raw, err := design.Examples.ReadFile("examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTemplates(t *testing.T) {
	c := fixture[Catalog](t, "catalog")
	for _, name := range []string{"default-development", "inventory", "review-agent", "parallel-review", "delivery"} {
		t.Run(name, func(t *testing.T) {
			g := fixture[Graph](t, name)
			plan, issues := Compile(g, c)
			if len(issues) != 0 || len(plan.Entries) != 1 {
				t.Fatal(issues)
			}
			g.Edges = append(g.Edges, g.Edges[0])
			if _, issues = Compile(g, c); len(issues) == 0 {
				t.Fatal("允许了同一个执行出口分叉")
			}
		})
	}
}

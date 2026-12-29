package board

import (
	"errors"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestBlueprintConflictAndRestore(t *testing.T) {
	b, _ := openBoard(t, 1)
	p := sampleProject(t, b)
	h := must(b.CreateBlueprint(p.ID, "历史", false, bp.Graph{Format: 1, Variables: []bp.Variable{
		{ID: "check", Name: "检查", Type: "bool", Initial: true},
	}}))
	original := must(b.Revision(h.ID, 1))
	next := must(b.SaveBlueprint(h.ID, 1, bp.Graph{Format: 1}))
	if _, err := b.SaveBlueprint(h.ID, 1, original.Graph); !errors.Is(err, ErrBlueprintConflict) {
		t.Fatalf("应拒绝过期草稿，得到 %v", err)
	}
	restored := must(b.SaveBlueprint(h.ID, next.SavedVersion, original.Graph))
	versions := must(b.Versions(h.ID))
	if restored.ActiveVersion != 3 || len(versions) != 3 {
		t.Fatal(restored, versions)
	}
	for i, v := range versions {
		rev := must(b.Revision(h.ID, v.Version))
		if v.Version != 3-i || v.CreatedAt != rev.CreatedAt || v.CreatedAt == "" {
			t.Fatal(versions)
		}
		if v.Version == 2 {
			if len(rev.Graph.Variables) != 0 {
				t.Fatal("恢复后第二版被改写")
			}
		} else if encode(rev.Graph) != encode(original.Graph) {
			t.Fatal("历史版本或恢复结果与原图不符", rev)
		}
	}
}

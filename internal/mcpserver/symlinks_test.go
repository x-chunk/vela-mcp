package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"go.xchunk.org/vela/api"
)

func TestConciseSummaryExposesSymlinkTargetAndEffectiveVisibility(t *testing.T) {
	target := "docs/report.md"
	file := summarizeFile(api.Object{Path: "docs/report.md", Kind: api.KindFile, Visibility: api.Public, EffectiveVisibility: api.Public, Revision: 3})
	b, _ := json.Marshal(file)
	if strings.Contains(string(b), "kind") || strings.Contains(string(b), "target") || strings.Contains(string(b), "effective_visibility") {
		t.Fatalf("file summary grew symlink fields: %s", b)
	}
	link := summarizeFile(api.Object{Path: "pub/report.md", Kind: api.KindSymlink, Visibility: api.Public, EffectiveVisibility: api.Private, Revision: 1, Target: &api.SymlinkTarget{ID: "x", Path: &target, State: api.TargetTrashed}})
	if link.Kind != api.KindSymlink || link.EffectiveVisibility != api.Private || link.Target == nil || *link.Target.Path != target || link.Target.State != api.TargetTrashed {
		t.Fatalf("symlink summary lost target details: %+v", link)
	}
}

func TestIsSymlinkFailureExplainsRecovery(t *testing.T) {
	res := failure(&api.Error{Code: api.CodeIsSymlink, Message: "path holds a symlink"})
	detail := res.StructuredContent.(map[string]any)["error"].(map[string]any)
	if detail["code"] != "is_symlink" || !strings.Contains(detail["recovery"].(string), "target file") {
		t.Fatalf("unexpected failure detail: %v", detail)
	}
}

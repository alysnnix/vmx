package initwf

import (
	"strings"
	"testing"
)

func FuzzRewriteWorkflow(f *testing.F) {
	f.Add("jobs:\n  ci:\n    runs-on: ubuntu-latest\n", false)
	f.Add("jobs:\n  mac:\n    runs-on: macos-latest\n", true)
	f.Add("runs-on: ${{ vars.VMX_ONLINE }}\n", true)

	f.Fuzz(func(t *testing.T, content string, solo bool) {
		out, n := RewriteWorkflow(content, solo)
		if n < 0 {
			t.Fatalf("negative change count %d", n)
		}
		if n > 0 && !strings.Contains(out, TargetExpr(solo)) {
			t.Fatalf("changed=%d but target expr missing", n)
		}
	})
}

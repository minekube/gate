package vivianite

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// One player must not take all memory of the machine, and Gate has to outlive
// what it started.
func TestMemoryOfDynamicBackendsIsLimited(t *testing.T) {
	// The stand-in is this test in Go, which needs far more than Vivianite
	s, folder, _ := newTest(t, Options{Backends: lobbies[:1], DynamicMemoryMB: 1 << 20})
	_, err := run(t, s)
	require.NoError(t, err)
	_, err = s.AddBackend(context.Background(), lobbies[1])
	require.NoError(t, err)
	started, _ := pids(t, folder)
	require.Len(t, started, 2)
	for i, limit := range []string{"unlimited", fmt.Sprint(1 << 40)} {
		limits, err := os.ReadFile(fmt.Sprintf("/proc/%d/limits", started[i]))
		require.NoError(t, err)
		_, after, _ := strings.Cut(string(limits), "Max data size")
		require.Equal(t, limit, strings.Fields(after)[0])
		score, err := os.ReadFile(fmt.Sprintf("/proc/%d/oom_score_adj", started[i]))
		require.NoError(t, err)
		require.Equal(t, "1000", strings.TrimSpace(string(score)))
	}
}

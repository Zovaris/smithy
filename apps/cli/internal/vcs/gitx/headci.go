package gitx

import (
	"path"
	"strconv"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// HeadCI sums the checks of commit sha, the head of the pull request at address pr, read one by one, with an error when they cannot be read.
func HeadCI(pr, sha string) (CI, error) {
	n, _ := strconv.Atoi(path.Base(pr))
	runs, unseen, err := ghx.HeadRuns(PRRepo(pr), n, sha)
	if err != nil {
		return CI{}, err
	}
	all := make([]Rollup, len(runs))
	for i, r := range runs {
		all[i] = Rollup{Name: r.Name, Context: r.Context, Status: r.Status, Conclusion: r.Conclusion, State: r.State}
	}
	return Evaluate(all, nil).WithUnseen(unseen), nil
}

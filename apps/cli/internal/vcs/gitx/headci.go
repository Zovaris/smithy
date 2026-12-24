package gitx

import "github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"

// HeadCI sums the checks of commit sha read one by one, with an error when the token may not read them.
func HeadCI(repo, sha string) (CI, error) {
	runs, err := ghx.HeadRuns(repo, sha)
	if err != nil {
		return CI{}, err
	}
	all := make([]Rollup, len(runs))
	for i, r := range runs {
		all[i] = Rollup{Name: r.Name, Context: r.Context, Status: r.Status, Conclusion: r.Conclusion, State: r.State}
	}
	return Evaluate(all, nil), nil
}

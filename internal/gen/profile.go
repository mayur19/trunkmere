package gen

import "fmt"

// Profile sets the size of every generated input.
type Profile struct {
	Name       string
	Files      int // live files at the end of the history
	Changesets int // log entries, including the initial import
	Authors    int
	CIJobs     int // jobs in the checkout trace
	Queries    int // reference queries
	GitRepos   []GitRepoSize
	Full       bool // only full-scale runs count toward the bars
}

// GitRepoSize is one generated Git repository.
type GitRepoSize struct {
	Files   int
	Commits int
}

// Profiles, smallest first. Only "full" is eligible for the bars.
var Profiles = []Profile{
	{Name: "smoke", Files: 2_000, Changesets: 1_000, Authors: 50, CIJobs: 2_000, Queries: 100,
		GitRepos: []GitRepoSize{{200, 50}, {500, 120}}},
	{Name: "small", Files: 50_000, Changesets: 20_000, Authors: 500, CIJobs: 20_000, Queries: 400,
		GitRepos: []GitRepoSize{{2_000, 500}, {10_000, 2_000}}},
	{Name: "medium", Files: 500_000, Changesets: 200_000, Authors: 2_000, CIJobs: 100_000, Queries: 1_000,
		GitRepos: []GitRepoSize{{5_000, 1_000}, {20_000, 5_000}, {50_000, 10_000}}},
	{Name: "full", Files: 5_000_000, Changesets: 2_000_000, Authors: 5_000, CIJobs: 1_000_000, Queries: 2_000,
		GitRepos: []GitRepoSize{{2_000, 500}, {10_000, 2_000}, {20_000, 5_000}, {40_000, 10_000}, {60_000, 20_000}},
		Full:     true},
}

// ProfileByName looks a profile up.
func ProfileByName(name string) (Profile, error) {
	for _, p := range Profiles {
		if p.Name == name {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("unknown profile %q (want smoke, small, medium or full)", name)
}

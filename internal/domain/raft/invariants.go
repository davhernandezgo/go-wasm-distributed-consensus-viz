package raft

import "fmt"

// CheckInvariants verifies Raft's formal safety guarantees across the current cluster state.
func CheckInvariants(nodes []*Node) SafetyReport {
	checks := []InvariantCheck{
		checkElectionSafety(nodes),
		checkLogMatching(nodes),
		checkCommitAgreement(nodes),
	}
	allPassed := true
	for _, c := range checks {
		if !c.Passed {
			allPassed = false
			break
		}
	}
	return SafetyReport{
		AllPassed: allPassed,
		Checks:    checks,
	}
}

func checkElectionSafety(nodes []*Node) InvariantCheck {
	leadersPerTerm := make(map[Term]NodeID)
	for _, n := range nodes {
		if n.Role() != RoleLeader {
			continue
		}
		if prev, exists := leadersPerTerm[n.Term()]; exists {
			return InvariantCheck{
				Name:   "Election Safety",
				Passed: false,
				Detail: fmt.Sprintf("Dual leaders %d and %d in Term %d", prev, n.ID(), n.Term()),
			}
		}
		leadersPerTerm[n.Term()] = n.ID()
	}
	return InvariantCheck{
		Name:   "Election Safety",
		Passed: true,
		Detail: "At most 1 leader per term",
	}
}

func checkLogMatching(nodes []*Node) InvariantCheck {
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			limit := a.LastLogIndex()
			if b.LastLogIndex() < limit {
				limit = b.LastLogIndex()
			}
			// Find highest shared (index, term) match and verify entire prefix matches.
			for idx := limit; idx >= 1; idx-- {
				ea, okA := a.EntryAt(idx)
				eb, okB := b.EntryAt(idx)
				if !okA || !okB || ea.Term != eb.Term {
					continue
				}
				for k := LogIndex(1); k <= idx; k++ {
					ka, _ := a.EntryAt(k)
					kb, _ := b.EntryAt(k)
					if ka.Term != kb.Term || ka.Command != kb.Command {
						return InvariantCheck{
							Name:   "Log Matching",
							Passed: false,
							Detail: fmt.Sprintf("Prefix mismatch between N%d and N%d at idx %d (shared idx %d)", a.ID(), b.ID(), k, idx),
						}
					}
				}
				break
			}
		}
	}
	return InvariantCheck{
		Name:   "Log Matching",
		Passed: true,
		Detail: "Matching (index, term) implies identical prefix",
	}
}

func checkCommitAgreement(nodes []*Node) InvariantCheck {
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			minCommit := a.CommitIndex()
			if b.CommitIndex() < minCommit {
				minCommit = b.CommitIndex()
			}
			for idx := LogIndex(1); idx <= minCommit; idx++ {
				ea, okA := a.EntryAt(idx)
				eb, okB := b.EntryAt(idx)
				if !okA || !okB || ea.Term != eb.Term || ea.Command != eb.Command {
					return InvariantCheck{
						Name:   "State Machine Safety",
						Passed: false,
						Detail: fmt.Sprintf("Committed divergence between N%d and N%d at idx %d", a.ID(), b.ID(), idx),
					}
				}
			}
		}
	}
	return InvariantCheck{
		Name:   "State Machine Safety",
		Passed: true,
		Detail: "All committed indices agree across nodes",
	}
}

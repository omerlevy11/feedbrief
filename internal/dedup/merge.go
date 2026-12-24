package dedup

import (
	"slices"

	"github.com/omerlevy11/feedbrief/internal/urlnorm"
)

// Merge combines stories that groups say report the same event, such as
// two outlets' differently worded headlines that title matching missed.
// Each group lists story IDs. Within a merged story the earliest dated
// story leads (undated ones come last, ties go to input order); the others'
// reports join AlsoReportedBy, and ConfirmedBy is recounted from the union
// of the stories' trusted outlets.
//
// Groups come from an outside matcher, so they are checked: unknown IDs are
// dropped, a story joins at most one group (the first that names it), and a
// group left with fewer than two stories does nothing. A merged story takes
// the place of its first member; the result is not re-ranked. stories is
// not modified.
func Merge(stories []Story, groups [][]string) []Story {
	index := make(map[string]int, len(stories))
	for i, s := range stories {
		index[s.ID] = i
	}

	// owner[i] is the index of the first story in i's group, or -1.
	owner := make([]int, len(stories))
	for i := range owner {
		owner[i] = -1
	}
	members := make(map[int][]int)
	for _, g := range groups {
		var idx []int
		for _, id := range g {
			i, ok := index[id]
			if ok && owner[i] == -1 && !slices.Contains(idx, i) {
				idx = append(idx, i)
			}
		}
		if len(idx) < 2 {
			continue
		}
		slices.Sort(idx)
		for _, i := range idx {
			owner[i] = idx[0]
		}
		members[idx[0]] = idx
	}

	out := make([]Story, 0, len(stories))
	for i, s := range stories {
		switch owner[i] {
		case -1:
			out = append(out, s)
		case i:
			group := make([]Story, len(members[i]))
			for j, m := range members[i] {
				group[j] = stories[m]
			}
			out = append(out, combine(group))
		}
	}
	return out
}

// combine merges stories given in input order.
func combine(group []Story) Story {
	lead := 0
	for i, s := range group {
		if earlier(s, group[lead]) {
			lead = i
		}
	}
	out := group[lead]
	out.AlsoReportedBy = nil

	// Reports are the same when their source and normalized link match, as
	// in Group.
	type key struct{ source, link string }
	keyOf := func(source, link string) key {
		if norm, err := urlnorm.Normalize(link); err == nil {
			link = norm
		}
		return key{source, link}
	}
	seen := map[key]bool{keyOf(out.Source, out.URL): true}
	add := func(r Ref) {
		k := keyOf(r.Source, r.URL)
		if !seen[k] {
			seen[k] = true
			out.AlsoReportedBy = append(out.AlsoReportedBy, r)
		}
	}
	hosts := make(map[string]bool)
	for i, s := range group {
		if i != lead {
			add(Ref{Source: s.Source, Title: s.Title, Summary: s.Summary, URL: s.URL})
		}
		for _, r := range s.AlsoReportedBy {
			add(r)
		}
		for _, h := range s.trustedHosts {
			hosts[h] = true
		}
		if out.Image == "" {
			out.Image = s.Image
		}
	}
	out.trustedHosts = sortedKeys(hosts)
	out.ConfirmedBy = len(out.trustedHosts)
	return out
}

// earlier reports whether a was published before b; undated stories are
// never earlier than dated ones.
func earlier(a, b Story) bool {
	switch {
	case a.Published == nil:
		return false
	case b.Published == nil:
		return true
	default:
		return a.Published.Before(*b.Published)
	}
}

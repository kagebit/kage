package rules

import (
	"slices"

	"github.com/kagebit/kage/internal/model"
)

// AppliesTo reports whether a rule runs on services from the given source.
func (s *Set) AppliesTo(ruleID string, source model.Source) bool {
	r, ok := s.rule(ruleID)
	return ok && slices.Contains(r.AppliesTo, string(source))
}

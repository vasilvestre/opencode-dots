package repos

import (
	"errors"
)

func init() { Register(classify{}) }

// classify says whether an item is rated 1, 2 or 3 before the dot publishes (ADR 0040).
// `off` is for a repository whose owner reads everything the dot does anyway: the
// ceiling alone decides (ADR 0054).
type classify struct{}

func (classify) Key() string { return "classify" }
func (classify) Doc() string {
	return "on (default) rates each item 1, 2 or 3 and holds level 3 for a person; off skips the rating, the autonomy ceiling alone decides; refused on client and strict repositories (ADR 0054)"
}

func (classify) Check(v any) error {
	if s, ok := v.(string); !ok || (s != "on" && s != "off") {
		return errors.New("must be on or off")
	}
	return nil
}

func (classify) Emit(*Resolved, *Output) error { return nil }

// Modify hands an explicit value to the rules as a `classify` input; an absent key
// emits nothing, so a repository that never heard of it behaves as before.
func (classify) Modify(r *Resolved, out *Output, from int) error {
	mode, _ := r.Values["classify"].(string)
	if t, _ := r.Values["trust"].(string); mode == "off" && (t == "client" || t == "strict") {
		return errors.New("classify off is refused on a " + t + " repository")
	}
	for i := from; i < len(out.Rules); i++ {
		if out.Rules[i].Inputs == nil {
			out.Rules[i].Inputs = map[string]string{}
		}
		out.Rules[i].Inputs["classify"] = mode
	}
	return nil
}

package scoring

import (
	"reflect"
	"sort"
	"testing"
)

func TestReconcileKeepsPointsForKnownChoicesAndStartsNewOnesAtZero(t *testing.T) {
	cfg := DefaultConfig()
	got, unscored := cfg.Reconcile([]string{"$50,000 and above", "KES 1M to 5M", "Not sure yet"}, []string{"As soon as possible", "Next year"})
	if !reflect.DeepEqual(got.Budget, map[string]int{"$50,000 and above": 20, "KES 1M to 5M": 0, "Not sure yet": 0}) {
		t.Errorf("budget: %v", got.Budget)
	}
	if !reflect.DeepEqual(got.Timeline, map[string]int{"As soon as possible": 15, "Next year": 0}) {
		t.Errorf("timeline: %v", got.Timeline)
	}
	sort.Strings(unscored)
	if !reflect.DeepEqual(unscored, []string{"KES 1M to 5M", "Next year"}) {
		t.Errorf("new choices without points are reported: %v", unscored)
	}
	if got.Consultation != cfg.Consultation || got.HighFrom != cfg.HighFrom || got.HasBrief != cfg.HasBrief {
		t.Error("everything else in the scoring settings is untouched")
	}
	if len(cfg.Budget) != 5 {
		t.Error("the original configuration must not be modified")
	}
}

func TestReconcileDropsChoicesThatAreNoLongerOffered(t *testing.T) {
	got, unscored := DefaultConfig().Reconcile([]string{"Only this"}, []string{"And this"})
	if len(got.Budget) != 1 || len(got.Timeline) != 1 || len(unscored) != 2 {
		t.Fatalf("%v %v %v", got.Budget, got.Timeline, unscored)
	}
	if res := Compute(got, Inputs{BudgetRange: "$50,000 and above", Timeline: "As soon as possible"}); res.Factors[1].Points != 0 || res.Factors[2].Points != 0 {
		t.Errorf("a lead that chose a choice that was later removed scores 0 for it, it does not keep stale points: %+v", res.Factors[1:3])
	}
}

func TestReconcileIsStableWhenNothingChanges(t *testing.T) {
	cfg := DefaultConfig()
	got, unscored := cfg.Reconcile([]string{"Under $5,000", "$5,000 to $15,000", "$15,000 to $50,000", "$50,000 and above", "Not sure yet"}, []string{"As soon as possible", "1 to 3 months", "3 to 6 months", "Flexible"})
	if !reflect.DeepEqual(got, cfg) || len(unscored) != 0 {
		t.Errorf("the same choices change nothing: %v %v", got, unscored)
	}
}

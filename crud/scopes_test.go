package crud_test

import (
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

type scopeEntry struct {
	ID     int64
	CityID int64
	Active bool
}

func TestAllRowsKeepsTheSuppliedQuery(t *testing.T) {
	t.Parallel()
	before := model.Query[scopeEntry]().WhereEq("city_id", 42).OrderBy("id")
	if got := crud.AllRows(t.Context(), before); got != before {
		t.Fatal("AllRows replaced the host query")
	}
}

func TestScopeValueDefersTheFactory(t *testing.T) {
	t.Parallel()

	var calls int
	filter := crud.ScopeValue("city_id", "City", func(id int64) func(*model.Builder[scopeEntry]) *model.Builder[scopeEntry] {
		calls++
		if id != 0 {
			t.Fatalf("factory received city %d", id)
		}
		return func(q *model.Builder[scopeEntry]) *model.Builder[scopeEntry] {
			return q.WhereEq("city_id", id)
		}
	}).WithLabels(map[string]string{"ru": "Город"})
	if d := filter.Descriptor(); d.Key != "city_id" || d.Kind != resource.Integer || d.Labels["ru"] != "Город" {
		t.Fatalf("unexpected descriptor: %+v", d)
	}
	for _, raw := range []string{"north", "9223372036854775808"} {
		if _, err := filter.Prepare(raw); err == nil {
			t.Errorf("accepted invalid city %q", raw)
		}
	}
	predicate, err := filter.Prepare("0")
	if err != nil || calls != 0 {
		t.Fatalf("prepare: %v, %d factory calls", err, calls)
	}
	model.Query[scopeEntry]().WhereGroup(predicate)
	if calls != 1 {
		t.Fatalf("expected one factory call, got %d", calls)
	}
}

func TestScopeToggleOnlyAppliesWhenEnabled(t *testing.T) {
	t.Parallel()

	const key crud.Key[bool] = "active"
	var calls int
	filter := crud.ScopeToggle(key, "Active", func(q *model.Builder[scopeEntry]) *model.Builder[scopeEntry] {
		calls++
		return q.WhereEq("active", true)
	})
	if d := filter.Descriptor(); d.Key != string(key) || d.Kind != resource.Toggle {
		t.Fatalf("unexpected descriptor: %+v", d)
	}
	for _, enabled := range []bool{false, true} {
		_, raw, err := key.Set(enabled).Encode()
		if err != nil {
			t.Fatal(err)
		}
		predicate, err := filter.Prepare(raw)
		if err != nil {
			t.Fatal(err)
		}
		model.Query[scopeEntry]().WhereGroup(predicate)
		if (calls == 1) != enabled {
			t.Fatalf("toggle %t made %d calls", enabled, calls)
		}
	}
}

func TestScopeValuePassesAnExplicitFalse(t *testing.T) {
	t.Parallel()

	active := true
	filter := crud.ScopeValue("active", "Active", func(value bool) func(*model.Builder[scopeEntry]) *model.Builder[scopeEntry] {
		active = value
		return func(q *model.Builder[scopeEntry]) *model.Builder[scopeEntry] {
			return q.WhereEq("active", value)
		}
	})
	predicate, err := filter.Prepare("false")
	if err != nil || !active || filter.Descriptor().Kind != resource.Boolean {
		t.Fatalf("boolean filter preparation: %v, active %t", err, active)
	}
	model.Query[scopeEntry]().WhereGroup(predicate)
	if active {
		t.Fatal("false did not reach the boolean factory")
	}
}

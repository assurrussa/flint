package operations

import (
	"strings"
	"testing"

	"go.laravel.com/crypt"
)

func TestLegacyOperationPayload(t *testing.T) {
	ctx, _ := cleanupFixture(t)
	enc, err := crypt.From(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const legacy = `{"id":"legacy","actor":{"Namespace":"staff","Subject":"42"},"partition":"north",` +
		`"export":{"Filters":{"city":"Perm"},"RecordIDs":["2"]},"mapping":{}}`
	row := operationRow{ID: "legacy", Payload: enc.EncryptString(legacy)}
	in, err := row.decode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if in.Actor.Namespace != "staff" || in.Actor.Subject != "42" || in.Partition != "north" ||
		in.Export.Filters["city"] != "Perm" || len(in.Export.RecordIDs) != 1 || in.Export.RecordIDs[0] != "2" || in.Mapping == nil {
		t.Fatalf("legacy operation lost its owner, selection or mapping: %+v", in)
	}
	payload, err := in.seal(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := enc.DecryptString(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"actor":{"Namespace":"staff","Subject":"42"}`,
		`"export":{"Filters":{"city":"Perm"}`,
		`"RecordIDs":["2"]`,
		`"mapping":{}`,
	} {
		if !strings.Contains(raw, part) {
			t.Errorf("missing %s in %s", part, raw)
		}
	}
}

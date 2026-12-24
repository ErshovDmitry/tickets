package domain

import (
	"reflect"
	"strings"
	"testing"
)

// WHY: T-0006 — dictFromJSON is a hand-written field copy split across three
// helpers; a dropped assignment leaves a zero value with no compiler error,
// so this test pins every dict field against its same-named dictJSON field.
func TestDictFromJSONCoversEveryDictField(t *testing.T) {
	dj := dictJSONWithFieldNames()
	djNames := dictJSONStringFieldNames()

	headers := [5]string{"h0", "h1", "h2", "h3", "h4"}
	d := dictFromJSON(dj, headers)

	dVal := reflect.ValueOf(d).Elem()
	dType := dVal.Type()
	projected := make(map[string]bool, dType.NumField())
	for i := 0; i < dType.NumField(); i++ {
		field := dType.Field(i)
		if field.Name == "headers" {
			checkProjectedHeaders(t, dVal.Field(i), headers)
			continue
		}
		if field.Type.Kind() != reflect.String {
			t.Errorf("dict field %s: unexpected kind %s", field.Name, field.Type.Kind())
			continue
		}
		djName := exportedFieldName(field.Name)
		if !djNames[djName] {
			t.Errorf("dict field %s has no dictJSON field %s", field.Name, djName)
			continue
		}
		projected[djName] = true
		if got := dVal.Field(i).String(); got != djName {
			t.Errorf("dict.%s = %q, want %q (dictJSON.%s)", field.Name, got, djName, djName)
		}
	}

	for name := range djNames {
		if !projected[name] {
			t.Errorf("dictJSON field %s is never projected onto dict", name)
		}
	}
}

// WHY: T-0006 — every dictJSON string field carries its own field name, so a
// projected dict field that lost its assignment reads as an empty string.
func dictJSONWithFieldNames() dictJSON {
	var dj dictJSON
	typ := reflect.TypeFor[dictJSON]()
	val := reflect.ValueOf(&dj).Elem()
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Type.Kind() != reflect.String {
			continue
		}
		val.Field(i).SetString(typ.Field(i).Name)
	}
	return dj
}

// WHY: T-0006 — the set of dictJSON string fields is the other half of the
// both-ways name check; Headers is json.RawMessage and stays out of it.
func dictJSONStringFieldNames() map[string]bool {
	typ := reflect.TypeFor[dictJSON]()
	names := make(map[string]bool, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Type.Kind() != reflect.String {
			continue
		}
		names[typ.Field(i).Name] = true
	}
	return names
}

// WHY: T-0006 — dict fields are unexported, so their values are read through
// reflect without Interface(); the array is compared element by element.
func checkProjectedHeaders(t *testing.T, got reflect.Value, want [5]string) {
	t.Helper()
	if got.Kind() != reflect.Array || got.Len() != len(want) {
		t.Fatalf("dict.headers: kind %s len %d, want array of %d", got.Kind(), got.Len(), len(want))
	}
	for i := range want {
		if s := got.Index(i).String(); s != want[i] {
			t.Errorf("dict.headers[%d] = %q, want %q", i, s, want[i])
		}
	}
}

// WHY: T-0006 — the projection pairs an unexported dict field with the
// exported dictJSON field of the same name.
func exportedFieldName(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

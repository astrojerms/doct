package strictjson

import "testing"

func TestDigestFields(t *testing.T) {
	var record struct {
		SHA256 string `json:"sha256"`
	}
	if err := Decode([]byte(`{"sha256":"original"}`), &record, nil); err != nil || record.SHA256 != "original" {
		t.Fatalf("digest missing: %+v, %v", record, err)
	}
	for _, input := range []string{
		`{"SHA256":"case folded"}`, `{"sha256":"one","sha25\u0036":"two"}`,
		`{"sha256":null}`, `{"sha257":"unknown"}`,
	} {
		if Decode([]byte(input), &record, nil) == nil {
			t.Errorf("accepted %s", input)
		}
	}
	var names map[string]string
	for _, input := range []string{`{"256sha":"value"}`, `{"sha２５６":"value"}`, `{"":"value"}`} {
		if Decode([]byte(input), &names, nil) == nil {
			t.Errorf("accepted %s", input)
		}
	}
}

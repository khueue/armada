package jsonfmt

import "testing"

func TestMarshal(t *testing.T) {
	got, err := Marshal(map[string]any{"c": []string(nil), "a": map[string]int(nil), "b": "<&>"})
	want := "{\n  \"a\": {},\n  \"b\": \"<&>\",\n  \"c\": []\n}\n"
	if err != nil || string(got) != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
	if _, err := Marshal(func() {}); err == nil {
		t.Error("a function became JSON")
	}
}

package jsonfmt

import (
	"encoding/json/v2"
	"testing"
)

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

func TestUnmarshalLenient(t *testing.T) {
	for in, want := range map[string]string{
		`{"name":"cut \ud83d"}`:   "cut \uFFFD",
		"{\"name\":\"cut \xf0\"}": "cut \uFFFD",
		`{"name":"a","name":"b"}`: "b",
	} {
		var got struct {
			Name string `json:"name"`
		}
		if err := UnmarshalLenient([]byte(in), &got); err != nil || got.Name != want {
			t.Errorf("%s: got %q, %v, want %q", in, got.Name, err, want)
		}
		// What Armada's own files are read with refuses each of them.
		if err := json.Unmarshal([]byte(in), &got); err == nil {
			t.Errorf("%s: read by the strict way too", in)
		}
	}
	var v any
	if err := UnmarshalLenient([]byte("not json"), &v); err == nil {
		t.Error("read what is not JSON")
	}
}

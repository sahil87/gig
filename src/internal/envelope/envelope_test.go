package envelope

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/sahil87/gig/internal/toolkit"
)

func TestSuccess_WarningsAlwaysAnArrayAndSourcesOptional(t *testing.T) {
	out, err := Success(map[string]int{"a": 1}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if string(m["warnings"]) != "[]" || m["schema"] == nil || m["result"] == nil {
		t.Errorf("envelope = %s", out)
	}
	if _, ok := m["sources"]; ok {
		t.Error("nil sources must be omitted")
	}
	out, _ = Success(1, []string{"s"}, []string{"w"})
	json.Unmarshal(out, &m)
	if m["sources"] == nil {
		t.Error("sources missing")
	}
}

func TestFailureAndClassify(t *testing.T) {
	var m struct {
		Schema int
		Error  struct{ Code, Message string }
	}
	if err := json.Unmarshal(Failure(CodeUsage, "bad", ""), &m); err != nil || m.Schema != 1 || m.Error.Code != "usage" || m.Error.Message != "bad" {
		t.Errorf("failure = %+v, %v", m, err)
	}
	if code, exit := Classify(Usage("x %d", 1)); code != CodeUsage || exit != toolkit.ExitInvalidArgs {
		t.Errorf("usage -> %s %d", code, exit)
	}
	if code, exit := Classify(fmt.Errorf("wrapped: %w", Usage("x"))); code != CodeUsage || exit != toolkit.ExitInvalidArgs {
		t.Errorf("wrapped usage -> %s %d", code, exit)
	}
	if code, exit := Classify(errors.New("boom")); code != CodeOperational || exit != toolkit.ExitGeneralError {
		t.Errorf("plain -> %s %d", code, exit)
	}
}

func TestFailure_FieldIsOptional(t *testing.T) {
	for _, field := range []string{"", "roles.review.effort"} {
		var env struct {
			Schema int               `json:"schema"`
			Error  map[string]string `json:"error"`
		}
		out := Failure(CodeOperational, "refused", field)
		if err := json.Unmarshal(out, &env); err != nil {
			t.Fatal(err)
		}
		got, present := env.Error["field"]
		if env.Schema != 1 || env.Error["code"] != CodeOperational || env.Error["message"] != "refused" ||
			got != field || present != (field != "") {
			t.Errorf("Failure with field %q = %s", field, out)
		}
	}
}

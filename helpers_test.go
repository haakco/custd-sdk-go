package custd

import (
	"encoding/json"
	"reflect"
	"time"
)

// testTime reads an RFC 3339 time written in a test.
func testTime(value string) time.Time {
	found, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		panic(err)
	}
	return found
}

// sameJSON says whether two texts are the same JSON value, or both empty. The order of an object's fields is free.
func sameJSON(got, want string) bool {
	if got == want {
		return true
	}
	var gotValue, wantValue any
	if json.Unmarshal([]byte(got), &gotValue) != nil || json.Unmarshal([]byte(want), &wantValue) != nil {
		return false
	}
	return reflect.DeepEqual(gotValue, wantValue)
}

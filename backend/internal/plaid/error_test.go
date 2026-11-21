package plaid

import "testing"

func TestConfigDetail(t *testing.T) {
	cases := []struct {
		typ, want string
	}{
		{"INVALID_INPUT", "msg"},
		{"INVALID_REQUEST", "msg"},
		{"ITEM_ERROR", ""}, // may describe the user's bank or accounts: not logged
		{"API_ERROR", ""},
	}
	for _, c := range cases {
		e := &Error{ErrorType: c.typ, ErrorCode: "X", ErrorMessage: "msg"}
		if got := e.ConfigDetail(); got != c.want {
			t.Errorf("%s: ConfigDetail() = %q, want %q", c.typ, got, c.want)
		}
		if e.Error() != "plaid "+c.typ+"/X (request )" {
			t.Errorf("Error() must not include the message: %q", e.Error())
		}
	}
}

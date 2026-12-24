// Package core reads folders and groups. It never prints and knows no terminal.
package core

// Error is a failure as a fixed code and its details. The words are in locales/.
type Error struct {
	Code string
	Args map[string]string
}

func (e *Error) Error() string { return e.Code }

// Fail makes an Error from a code and pairs of detail name and value.
func Fail(code string, pairs ...string) *Error {
	e := &Error{Code: code, Args: map[string]string{}}
	for i := 0; i+1 < len(pairs); i += 2 {
		e.Args[pairs[i]] = pairs[i+1]
	}
	return e
}

func (e *Error) with(key, value string) *Error {
	e.Args[key] = value
	return e
}

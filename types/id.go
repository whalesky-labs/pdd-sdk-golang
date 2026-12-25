// Package types contains scalar types shared by generated services.
package types

import (
	"encoding/json"
	"errors"
)

// ID preserves digit strings, including leading zeros, and integer JSON literals of arbitrary length.
type ID string

func (id *ID) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*id = ""
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		*id = ID(value)
		return nil
	}
	if len(raw) == 0 {
		return errors.New("empty ID")
	}
	for _, digit := range raw {
		if digit < '0' || digit > '9' {
			return errors.New("expected a string or unsigned integer ID")
		}
	}
	*id = ID(raw)
	return nil
}

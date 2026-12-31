// Copyright 2024 Contributors to the Veraison project.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"

	"github.com/fxamacker/cbor/v2"
	"github.com/setrofim/yaml"
)

var em, emErr = cbor.EncOptions{
	IndefLength: cbor.IndefLengthForbidden,
	TimeTag:     cbor.EncTagRequired,
}.EncMode()

func retag(v interface{}) (interface{}, bool, error) { //nolint:gocritic
	var m map[string]interface{}

	mi, ok := v.(map[interface{}]interface{})
	if ok {
		m = make(map[string]interface{})

		for k, v := range mi {
			sk, ok := k.(string)
			if !ok {
				return v, false, nil
			}

			m[sk] = v
		}
	} else {
		m, ok = v.(map[string]interface{})
		if !ok {
			return v, false, nil
		}
	}

	if len(m) != 2 {
		return v, false, nil
	}

	tag, ok := m["tag"]
	if !ok {
		return v, false, nil
	}

	value, ok := m["value"]
	if !ok {
		return v, false, nil
	}

	var number uint64
	switch n := tag.(type) {
	case int:
		if n < 0 {
			return nil, false, fmt.Errorf("invalid tag number: %d", n)
		}
		number = uint64(n)
	case uint64: // larger than the maximum int
		number = n
	default:
		return nil, false, fmt.Errorf("invalid tag number: %v", tag)
	}

	return cbor.Tag{Number: number, Content: value}, true, nil
}

func retagRecursively(v interface{}) (interface{}, error) {
	out, retagged, err := retag(v)
	if err != nil {
		return nil, err
	}
	if retagged {
		tag := out.(cbor.Tag)
		tag.Content, err = retagRecursively(tag.Content)
		if err != nil {
			return nil, err
		}
		return tag, nil
	}

	switch t := v.(type) {
	case map[interface{}]interface{}:
		updated := make(map[interface{}]interface{})
		for key, val := range t {
			updated[key], err = retagRecursively(val)
			if err != nil {
				return nil, err
			}
		}
		return updated, nil
	case map[string]interface{}:
		updated := make(map[string]interface{})
		for key, val := range t {
			updated[key], err = retagRecursively(val)
			if err != nil {
				return nil, err
			}
		}
		return updated, nil
	case []interface{}:
		var updated []interface{}
		for _, val := range t {
			retaggedVal, err := retagRecursively(val)
			if err != nil {
				return nil, err
			}
			updated = append(updated, retaggedVal)
		}
		return updated, nil
	default:
		return v, nil
	}
}

func encodeCBOR(v interface{}) (interface{}, bool, error) { //nolint:gocritic
	m, ok := v.(map[string]interface{})
	if !ok {
		return v, false, nil
	}

	if len(m) != 1 {
		return v, false, nil
	}

	toEncode, ok := m["encodedCBOR"]
	if !ok {
		return v, false, nil
	}

	out, err := em.Marshal(toEncode)
	return out, true, err
}

func encodeCBORRecursively(v interface{}) (interface{}, error) {
	out, encoded, err := encodeCBOR(v)
	if err != nil {
		return nil, err
	}
	if encoded {
		return out, nil
	}

	switch t := v.(type) {
	case map[interface{}]interface{}:
		updated := make(map[interface{}]interface{})
		for key, val := range t {
			updated[key], err = encodeCBORRecursively(val)
			if err != nil {
				return nil, err
			}
		}
		return updated, nil
	case map[string]interface{}:
		updated := make(map[string]interface{})
		for key, val := range t {
			updated[key], err = encodeCBORRecursively(val)
			if err != nil {
				return nil, err
			}
		}
		return updated, nil
	case []interface{}:
		var updated []interface{}
		for _, val := range t {
			encodedVal, err := encodeCBORRecursively(val)
			if err != nil {
				return nil, err
			}
			updated = append(updated, encodedVal)
		}
		return updated, nil
	case cbor.Tag:
		updatedContent, err := encodeCBORRecursively(t.Content)
		if err != nil {
			return nil, err
		}

		return cbor.Tag{Number: t.Number, Content: updatedContent}, nil
	default:
		return v, nil
	}
}

func yaml2cbor(data []byte) ([]byte, error) {
	m := make(map[interface{}]interface{})

	err := yaml.Unmarshal(data, &m)
	if err != nil {
		return nil, err
	}

	retagged, err := retagRecursively(m)
	if err != nil {
		return nil, err
	}

	out, err := encodeCBORRecursively(retagged)
	if err != nil {
		return nil, err
	}

	return em.Marshal(out)
}

func init() {
	if emErr != nil {
		panic(emErr)
	}
}

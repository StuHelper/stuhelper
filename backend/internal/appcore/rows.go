package appcore

import "encoding/json"

// DecodeRow decodes a JSON projection and preserves the query error, including pgx.ErrNoRows.
func DecodeRow[T any](data []byte, err error) (T, error) {
	var item T
	if err == nil {
		err = json.Unmarshal(data, &item)
	}
	return item, err
}

func DecodeRows[T any](data [][]byte, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	items := make([]T, len(data))
	for i, raw := range data {
		if err = json.Unmarshal(raw, &items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}

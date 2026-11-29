package client

import "testing"

func TestDecodeArrayOrObjectKey(t *testing.T) {
	t.Parallel()
	type row struct {
		UUID string `json:"uuid"`
	}
	array, err := decodeArrayOrObjectKey[row]([]byte(`[{"uuid":"a"}]`), "executions")
	if err != nil || len(array) != 1 || array[0].UUID != "a" {
		t.Fatalf("array: %+v %v", array, err)
	}
	wrapped, err := decodeArrayOrObjectKey[row]([]byte(`{"executions":[{"uuid":"b"}]}`), "executions")
	if err != nil || len(wrapped) != 1 || wrapped[0].UUID != "b" {
		t.Fatalf("wrapped: %+v %v", wrapped, err)
	}
	empty, err := decodeArrayOrObjectKey[row]([]byte(`{"executions":null}`), "executions")
	if err != nil || len(empty) != 0 {
		t.Fatalf("null: %+v %v", empty, err)
	}
	if _, err := decodeArrayOrObjectKey[row]([]byte(`{"executions":{"uuid":"nope"}}`), "executions"); err == nil {
		t.Fatal("expected object-under-key to fail")
	}
}

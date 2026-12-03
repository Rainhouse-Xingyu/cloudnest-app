package store

import (
	"bytes"
	"errors"
	"testing"
)

func TestFrozenModelSchemaVersionRejectsChangedSQLAndAmbiguousPayloads(t *testing.T) {
	for _, raw := range [][]byte{
		nil,
		append(append([]byte(nil), modelSchemaV1JSON...), []byte(" {}")...),
		bytes.Replace(modelSchemaV1JSON, []byte(`"format_version": 1`), []byte(`"format_version": 2`), 1),
		bytes.Replace(modelSchemaV1JSON, []byte(ModelSchemaVersionV1), []byte("20261129_99_unreviewed"), 1),
		bytes.Replace(modelSchemaV1JSON, []byte("CREATE TABLE"), []byte("DROP TABLE"), 1),
		bytes.Replace(modelSchemaV1JSON, []byte("{{DATABASE_HEX}}"), []byte("636C6F75646E6573745F74657374"), 1),
		append([]byte(`{"unknown":true,`), modelSchemaV1JSON[1:]...),
	} {
		if catalog, err := decodeModelSchemaCatalog(raw); !errors.Is(err, ErrModelSchemaCatalog) || len(catalog.Statements) != 0 {
			t.Fatal("changed or ambiguous catalog exposed executable statements", err)
		}
	}
}

func TestFrozenModelSchemaCatalogDoesNotShareMutableStatements(t *testing.T) {
	first, err := ModelSchemaBaseline()
	if err != nil {
		t.Fatal(err)
	}
	first.Statements[0].SQL = "changed by a caller"
	second, err := ModelSchemaBaseline()
	if err != nil || second.Statements[0].SQL == first.Statements[0].SQL {
		t.Fatal("a caller changed the compiled migration catalog", err)
	}
}

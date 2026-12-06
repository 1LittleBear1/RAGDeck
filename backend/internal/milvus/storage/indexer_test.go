package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino-ext/components/indexer/milvus"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

type recordingDeleteClient struct {
	client.Client
	expressions []string
}

func (c *recordingDeleteClient) Delete(ctx context.Context, collection, partition, expr string) error {
	c.expressions = append(c.expressions, expr)
	return nil
}

func TestDeleteByIDsEscapesAndBatches(t *testing.T) {
	c := &recordingDeleteClient{}
	s := IndexerService{}
	if err := s.DeleteByIDs(context.Background(), "", nil); err != nil {
		t.Fatal(err)
	}
	s.config = &milvus.IndexerConfig{Client: c}
	ids := make([]string, 257)
	for i := range ids {
		ids[i] = "标识\"\\换行\n"
	}
	if err := s.DeleteByIDs(context.Background(), "kb", ids); err != nil {
		t.Fatal(err)
	}
	if len(c.expressions) != 2 {
		t.Fatal(c.expressions)
	}
	var count int
	for _, expr := range c.expressions {
		data, ok := strings.CutPrefix(expr, "id in ")
		if !ok {
			t.Fatal(expr)
		}
		var actual []string
		if err := json.Unmarshal([]byte(data), &actual); err != nil {
			t.Fatal(err)
		}
		for _, id := range actual {
			if id != ids[count] {
				t.Fatalf("主键发生变化 %q", id)
			}
			count++
		}
	}
	if count != len(ids) {
		t.Fatal(count)
	}
}

func (c *recordingDeleteClient) HasCollection(context.Context, string) (bool, error) {
	return false, nil
}
func TestRecoveryBeforeCollectionCreation(t *testing.T) {
	s := IndexerService{config: &milvus.IndexerConfig{Client: &recordingDeleteClient{}}}
	ids, err := s.DocumentVectorIDs(context.Background(), "new_kb", 9)
	if err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
}

func TestSnapshotColumnsPreserveVarChar(t *testing.T) {
	schema := entity.NewSchema().WithField(entity.NewField().WithName("id").WithIsPrimaryKey(true).WithDataType(entity.FieldTypeVarChar)).WithField(entity.NewField().WithName("content").WithDataType(entity.FieldTypeVarChar))
	cols, err := snapshotColumns([]interface{}{&FloatVectorSchema{ID: "abc", Content: "原文"}}, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 2 {
		t.Fatal(cols)
	}
	for _, c := range cols {
		if c.Type() != entity.FieldTypeVarChar {
			t.Fatal(c.Name(), c.Type())
		}
		v, err := c.GetAsString(0)
		if err != nil || v == "" {
			t.Fatal(v, err)
		}
	}
}

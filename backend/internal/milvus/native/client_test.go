package native

import (
	"context"
	"errors"
	"github.com/milvus-io/milvus-proto/go-api/v2/schemapb"
	"github.com/milvus-io/milvus/client/v2/entity"
	mc "github.com/milvus-io/milvus/client/v2/milvusclient"
	"google.golang.org/grpc"
	"interview-agents/internal/config"
	"reflect"
	"slices"
	"testing"
)

func TestWriteColumns(t *testing.T) {
	cols, err := writeColumns([]Row{{ID: "id", Vector: []float32{1, 0}, Content: "售后", MetadataJSON: []byte(`{"tenant_id":1}`)}})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, col := range cols {
		names = append(names, col.Name())
	}
	if !slices.Equal(names, []string{"id", "vector", "content", "metadata"}) {
		t.Fatal(names)
	}
}
func TestSearchRequest(t *testing.T) {
	const filter = `metadata["tenant_id"] == 1 && metadata["kb_id"] == 3 && metadata["category"] == "政策" && metadata["snapshot_version"] == 4`
	for _, tc := range []struct {
		field  string
		metric entity.MetricType
		vec    entity.Vector
	}{{"sparse", entity.BM25, entity.Text("条款")}, {"vector", entity.COSINE, entity.FloatVector{0, 1}}} {
		req, err := searchOption("docs", tc.field, tc.vec, tc.metric, filter, 7, 0.2).Request()
		if err != nil {
			t.Fatal(err)
		}
		params := entity.KvPairsMap(req.SearchParams)
		if req.Dsl != filter || req.CollectionName != "docs" || params["anns_field"] != tc.field || params["topk"] != "7" || params["metric_type"] != string(tc.metric) || !reflect.DeepEqual(req.OutputFields, []string{"id", "content", "metadata"}) {
			t.Fatal(req)
		}
		if tc.field == "sparse" && params["params"] != `{"drop_ratio_search":0.2}` {
			t.Fatal(params)
		}
	}
	c := new(Client)
	if _, err := c.BM25(context.Background(), "docs", "  ", "", 5); err == nil {
		t.Fatal("空查询应报错")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.BM25(ctx, "docs", "条款", filter, 5); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := c.Dense(ctx, "docs", []float32{1}, filter, 5); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type wireRecorder struct {
	collection *entity.Collection
	method     string
	fields     []*schemapb.FieldData
}

func (r *wireRecorder) Insert(_ context.Context, opt mc.InsertOption, _ ...grpc.CallOption) (mc.InsertResult, error) {
	req, err := opt.InsertRequest(r.collection)
	if err != nil {
		return mc.InsertResult{}, err
	}
	r.method = "insert"
	r.fields = req.FieldsData
	return mc.InsertResult{}, nil
}
func (r *wireRecorder) Upsert(_ context.Context, opt mc.UpsertOption, _ ...grpc.CallOption) (mc.UpsertResult, error) {
	req, err := opt.UpsertRequest(r.collection)
	if err != nil {
		return mc.UpsertResult{}, err
	}
	r.method = "upsert"
	r.fields = req.FieldsData
	return mc.UpsertResult{}, nil
}
func TestWriteRequestsAcrossSchemas(t *testing.T) {
	cols, err := writeColumns([]Row{{ID: "a", Content: "条款", Vector: []float32{1, 0}, MetadataJSON: []byte(`{"tenant_id":1}`)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		cfg := config.DefaultBM25Config()
		cfg.Enabled = enabled
		schema, err := buildSchema("docs", 2, cfg)
		if err != nil {
			t.Fatal(err)
		}
		w := &wireRecorder{collection: &entity.Collection{Schema: schema}}
		for _, method := range []string{"insert", "upsert"} {
			if _, err := persistRows(context.Background(), w, "docs", cols, method == "upsert"); err != nil {
				t.Fatal(err)
			}
			var fields []string
			for _, col := range w.fields {
				fields = append(fields, col.FieldName)
			}
			slices.Sort(fields)
			if w.method != method || !slices.Equal(fields, []string{"content", "id", "metadata", "vector"}) {
				t.Fatal(w.method, fields)
			}
		}
	}
}

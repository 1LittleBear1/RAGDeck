package config

import (
	"gopkg.in/yaml.v3"
	"math"
	"reflect"
	"testing"
)

func TestPageIndexDefaultsAndValidation(t *testing.T) {
	p := DefaultPageIndexConfig()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	if !p.Enabled || p.MinChunksForSummary != 12 || p.TreeRRFWeight != 0.9 || p.NavTimeoutMS != 1500 {
		t.Fatal(p)
	}
	if err := yaml.Unmarshal([]byte("enabled: false\nnav_timeout_ms: 50"), &p); err != nil || p.Enabled || p.NavTimeoutMS != 50 || p.MaxTreeChunks != 10 {
		t.Fatal(p, err)
	}
	for i := 1; i < reflect.TypeOf(p).NumField(); i++ {
		bad := p
		reflect.ValueOf(&bad).Elem().Field(i).SetZero()
		if bad.validate() == nil {
			t.Fatal(reflect.TypeOf(p).Field(i).Name)
		}
	}
	p.TreeRRFWeight = math.NaN()
	if p.validate() == nil {
		t.Fatal("接受了非数权重")
	}
}

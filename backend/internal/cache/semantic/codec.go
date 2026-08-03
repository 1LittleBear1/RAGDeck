package semantic

import (
	"encoding/json"
	"fmt"
)

// EncodeEntry 将 Entry 序列化为 JSON 字节，写入前会先校验完整性。
func EncodeEntry(entry *Entry) ([]byte, error) {
	if err := entry.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(entry)
}

// DecodeEntry 将 JSON 字节反序列化为 Entry，读取后会校验完整性。
func DecodeEntry(data []byte) (*Entry, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("entry payload is empty")
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}
	if err := entry.Validate(); err != nil {
		return nil, err
	}
	return &entry, nil
}

---
title: 示例服务配置
---

# 本地服务配置

本示例演示如何读取队列容量，并在启动时检查配置。示例参数可在本地独立使用。

## 启动检查

```go
func validate(capacity int) bool {
	return capacity > 0
}
```

~~~yaml
worker:
  # 单实例队列容量
  queue:
    capacity: 64
~~~

## 配置项

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| capacity | 64 | 单个实例允许排队的任务数 |
| timeout | 30 | 等待任务完成的最长秒数 |

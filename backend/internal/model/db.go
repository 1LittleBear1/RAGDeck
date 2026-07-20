package model

import "gorm.io/gorm"

// getDB 全局数据库访问函数，由 repository 层通过 SetDBGetter 注入。
var getDB func() *gorm.DB

// SetDBGetter 注入共享的数据库访问函数，由 repository 层在初始化时调用。
func SetDBGetter(getter func() *gorm.DB) {
	getDB = getter
}

// GetDB 返回共享的数据库句柄，供需要直接访问 DB 的调用方使用；未初始化时返回 nil。
func GetDB() *gorm.DB {
	if getDB == nil {
		return nil
	}
	return getDB()
}

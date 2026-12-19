package api

import (
	"net/http"

	"github.com/Felix2yu/zhichang/internal/store/postgres"
)

// writeQueryError：参数校验错误回 400 中文提示；数据库等内部故障记日志并回 500 通用文案。
func writeQueryError(w http.ResponseWriter, err error) {
	if postgres.IsValidation(err) {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteInternalError(w, err)
}

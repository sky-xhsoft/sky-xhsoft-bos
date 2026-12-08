package listops

import (
	"fmt"
	"strconv"
)

const MaxScopeRows = 5000

type ScopeRequest struct {
	Scope string   `json:"scope"`
	IDs   []string `json:"ids"`
}

type ScopeResult struct {
	Scope string   `json:"scope"`
	IDs   []string `json:"ids"`
	Count int      `json:"count"`
}

// ResolveScope consumes IDs already constrained by the shared authorized query.
// Page and selection IDs are frozen by the caller; they must never be recomputed from a later page offset.
// This read-only result is not a write plan or an authorization token. Mutations must recheck policy and versions.
func ResolveScope(request ScopeRequest, authorized []string) (ScopeResult, error) {
	result := ScopeResult{Scope: request.Scope, IDs: []string{}}
	if len(authorized) > MaxScopeRows {
		return result, fmt.Errorf("范围超过%d条，请收窄查询条件", MaxScopeRows)
	}
	allowed := map[string]bool{}
	for _, id := range authorized {
		allowed[id] = true
	}
	if request.Scope == "result" {
		if len(request.IDs) != 0 {
			return result, fmt.Errorf("结果集范围不能混入选中ID")
		}
		result.IDs = append(result.IDs, authorized...)
	} else {
		if request.Scope != "page" && request.Scope != "selected" {
			return result, fmt.Errorf("操作范围无效")
		}
		if len(request.IDs) > 100 {
			return result, fmt.Errorf("当前页或选中行最多100条")
		}
		if request.Scope == "selected" && len(request.IDs) == 0 {
			return result, fmt.Errorf("请在要选择的行首打勾确认！")
		}
		seen := map[string]bool{}
		for _, id := range request.IDs {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n < 1 || strconv.FormatInt(n, 10) != id || seen[id] {
				return result, fmt.Errorf("记录ID无效或重复")
			}
			if !allowed[id] {
				return result, fmt.Errorf("记录不存在、不符合当前条件或无权访问，请刷新列表")
			}
			seen[id] = true
			result.IDs = append(result.IDs, id)
		}
	}
	result.Count = len(result.IDs)
	return result, nil
}

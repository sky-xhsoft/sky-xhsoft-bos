package listops

import (
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func TestG2FieldInBatchFailure(t *testing.T) {
	err := &pgconn.PgError{Code: "ZV422", ColumnName: "amount", Message: "已超过额度"}
	result := rowFailure(PlanRow{Index: 4, Action: "update", Record: Record{ID: "15"}}, err)
	if result.Field != "amount" || result.Index != 4 || result.ID != "15" || result.Error != "amount：已超过额度" {
		t.Fatal(result)
	}
}

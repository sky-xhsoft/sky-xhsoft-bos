package testfixtures

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/system"
)

const WaitProcessID int64 = 972253

const jobSchema = `INSERT INTO sys_process(id,name,description,handler_key,handler_version)
 VALUES(972253,'Q4测试取消等待','隔离回归夹具，生产不安装','q4.test.wait','1') ON CONFLICT(id) DO NOTHING;
 INSERT INTO sys_process_para(id,sys_process_id,orderno,name,description,valuetype,valuelength,valuedefault,nullable)
 VALUES(972253,972253,10,'delay_ms','等待毫秒','N',20,'2000','N') ON CONFLICT(id) DO NOTHING;`

// AttachJobs is called only by the guarded test binary. Production NewService
// retains the normal registry without any sleeping test handler.
func AttachJobs(service *system.Service) {
	if err := service.RegisterLocal(system.HandlerSpec{
		Key: "q4.test.wait", Version: "1", Timeout: 6 * time.Second, MaxAttempts: 1, RetrySafe: true,
	}, waitHandler{}); err != nil {
		panic(err)
	}
}

type waitHandler struct{}

func (waitHandler) Run(ctx context.Context, _ pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	var params map[string]any
	if err := json.Unmarshal(rc.Params, &params); err != nil {
		return system.JobResult{}, err
	}
	delay, err := waitDelay(params["delay_ms"])
	if err != nil {
		return system.JobResult{}, err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return system.JobResult{}, ctx.Err()
	case <-timer.C:
		return system.JobResult{Message: "测试等待完成"}, nil
	}
}

var delayNumber = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)

func waitDelay(value any) (time.Duration, error) {
	if value == nil {
		return time.Second, nil
	}
	text := fmt.Sprint(value)
	if len(text) <= 64 && delayNumber.MatchString(text) {
		number, ok := new(big.Rat).SetString(text)
		if ok && number.IsInt() && number.Num().IsInt64() {
			n := number.Num().Int64()
			if n >= 1 && n <= 5000 {
				return time.Duration(n) * time.Millisecond, nil
			}
		}
	}
	return 0, fmt.Errorf("等待毫秒必须为1至5000的整数")
}

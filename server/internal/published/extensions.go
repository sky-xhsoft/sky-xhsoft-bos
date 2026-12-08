package published

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type Validator func(context.Context, pgx.Tx, Snapshot) ([]Issue, error)

var validators []Validator

// RegisterValidator is called by domain packages during Go initialization. The
// store imports those packages for both deployment commands and API/worker boot.
func RegisterValidator(validator Validator) { validators = append(validators, validator) }

type Preparer func(context.Context, pgx.Tx) error

var preparers []Preparer

func RegisterPreparer(prepare Preparer) { preparers = append(preparers, prepare) }

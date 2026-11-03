package repository

import (
	"context"

	"catalog-desk/internal/model"
)

type AuthorizationAuditRepository struct{ DB DBTX }

func (r AuthorizationAuditRepository) Append(ctx context.Context, value model.AuthorizationAudit) error {
	_, err := r.DB.ExecContext(
		ctx,
		`INSERT INTO authorization_audit(actor_id,action,resource_key,target_key,before_state,after_state,request_id)
			VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7)`,
		value.ActorID,
		value.Action,
		value.Resource,
		value.Target,
		string(value.Before),
		string(value.After),
		value.RequestID,
	)
	return err
}

package ptr

import (
	"time"

	"api/pkg/utils/types"

	github_google_uuid "github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TimestampPointerOrNil(val pgtype.Timestamp) *time.Time {
	if !val.Valid {
		return nil
	}
	return &val.Time
}

func TimestampTZPointerOrNil(val pgtype.Timestamptz) *time.Time {
	if !val.Valid {
		return nil
	}
	return &val.Time

}
func TextPointerOrNil(val pgtype.Text) *string {
	if !val.Valid {
		return nil
	}
	return &val.String
}

func Int2PointerOrNil[res types.Numeric](val pgtype.Int2) *res {
	if !val.Valid {
		return nil
	}

	result := res(val.Int16)

	return &result
}

func Int4PointerOrNil[res types.Numeric](val pgtype.Int4) *res {
	if !val.Valid {
		return nil
	}

	result := res(val.Int32)

	return &result
}

func Int8PointerOrNil[res types.Numeric](val pgtype.Int8) *res {
	if !val.Valid {
		return nil
	}

	result := res(val.Int64)

	return &result
}

func UUIDPointerOrNil(val pgtype.UUID) *github_google_uuid.UUID {
	if !val.Valid {
		return nil
	}
	u := github_google_uuid.UUID(val.Bytes)
	return &u
}

func PointerToText(val *string) pgtype.Text {
	if val == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{
		String: *val,
		Valid:  true,
	}
}

func PointerToPGUUID(val *github_google_uuid.UUID) pgtype.UUID {
	if val == nil {
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: *val, Valid: true}
}

func PointerToInt4[T types.Numeric](val *T) pgtype.Int4 {
	if val == nil {
		return pgtype.Int4{Valid: false}
	}
	return pgtype.Int4{Int32: int32(*val), Valid: true}
}

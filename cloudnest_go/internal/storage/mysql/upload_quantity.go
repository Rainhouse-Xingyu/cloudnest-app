package mysql

import (
	"fmt"

	"cloudenest_go/internal/service/contract"
	"gorm.io/gorm"
)

// Acquire only AFTER inserting the candidate task, in READ COMMITTED. A
// cancellation tombstone must be able to win its unique initialization key
// while a late initializer still holds its owner ledger but has not inserted.
// Contenders serialize the bounded count after insertion: the next holder sees
// the previous commit, includes its own row, and rolls back an excess row.
// Tombstone transactions never acquire a user ledger or file/namespace lock
// after this guard; ordinary initializers already hold their user ledgers.
func lockUploadQuantityNamespaces(tx *gorm.DB, users ...int64) error {
	keys := make([]string, 0, len(users))
	for _, uid := range users {
		if uid <= 0 {
			return contract.ErrForbidden
		}
		keys = append(keys, fmt.Sprintf("upload-quantity:%d", uid))
	}
	return lockFileNamespaces(tx, keys...)
}

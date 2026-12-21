package moderation

import "github.com/jackc/pgx/v5"

// ContentTx keeps the task phase of catalog changes and account closure in
// the same transaction, after all participating domains have locked content.
type ContentTx struct {
	pgx.Tx
	updates []func() error
}

// UpdateTasks runs immediately for a standalone domain operation. Cross-domain
// operations finish all task changes synchronously before audit and commit.
func UpdateTasks(tx pgx.Tx, update func() error) error {
	if ordered, ok := tx.(*ContentTx); ok {
		ordered.updates = append(ordered.updates, update)
		return nil
	}
	return update()
}

func (tx *ContentTx) Finish() error {
	for _, update := range tx.updates {
		if err := update(); err != nil {
			return err
		}
	}
	return nil
}

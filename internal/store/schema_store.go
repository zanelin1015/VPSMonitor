package store

import "fmt"

func (s *SQLiteStore) init() error {
	pragmas := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA foreign_keys=ON;`,
		`PRAGMA busy_timeout=5000;`,
	}
	for _, pragma := range pragmas {
		if _, err := s.db.Exec(pragma); err != nil {
			return fmt.Errorf("apply pragma %q: %w", pragma, err)
		}
	}

	if err := s.createSchemaTables(); err != nil {
		return err
	}
	if err := s.migrateLegacySchema(); err != nil {
		return err
	}
	if err := s.createSchemaIndexes(); err != nil {
		return err
	}
	if err := s.seedClientServicePeriods(); err != nil {
		return fmt.Errorf("seed client service periods: %w", err)
	}
	return s.retireLegacySettings()
}

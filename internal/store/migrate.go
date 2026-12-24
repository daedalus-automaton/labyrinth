package store

// migrateSchema brings older databases up to the current shape: it adds the
// effort, priority and commit_hash columns and drops group_path (group data is
// discarded by design).
func (s *Store) migrateSchema() error {
	hasEffort, hasGroupPath, hasCommitHash, hasPriority := false, false, false, false
	rows, err := s.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return err
		}
		switch name {
		case "effort":
			hasEffort = true
		case "group_path":
			hasGroupPath = true
		case "commit_hash":
			hasCommitHash = true
		case "priority":
			hasPriority = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasEffort {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN effort TEXT NOT NULL DEFAULT ''`); err != nil {
			// A concurrent first open may have added the column between the
			// pragma check above and this ALTER, making the failure a spurious
			// duplicate column; proceed if the column now exists.
			now, cerr := s.hasColumn("effort")
			if cerr != nil || !now {
				return err
			}
		}
	}
	if !hasCommitHash {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN commit_hash TEXT`); err != nil {
			// Same spurious duplicate-column race as the effort column above.
			now, cerr := s.hasColumn("commit_hash")
			if cerr != nil || !now {
				return err
			}
		}
	}
	if !hasPriority {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN priority TEXT NOT NULL DEFAULT ''`); err != nil {
			// Same spurious duplicate-column race as the effort column above.
			now, cerr := s.hasColumn("priority")
			if cerr != nil || !now {
				return err
			}
		}
	}
	if hasGroupPath {
		// A file too old for DROP COLUMN keeps the column dormant rather than
		// failing the open; no query references it anymore.
		_, _ = s.db.Exec(`ALTER TABLE tasks DROP COLUMN group_path`)
	}
	return nil
}

// hasColumn reports whether the tasks table currently has the named column.
func (s *Store) hasColumn(col string) (bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

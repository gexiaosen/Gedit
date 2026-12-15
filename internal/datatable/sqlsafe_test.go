package datatable

import "testing"

func TestValidateReadOnlySQL(t *testing.T) {
	valid := []string{
		"SELECT * FROM rows",
		"select title, due FROM rows WHERE status = 'open' ORDER BY due ASC LIMIT 20",
		"SELECT COUNT(*) FROM rows",
	}
	for _, q := range valid {
		if err := ValidateReadOnlySQL(q); err != nil {
			t.Errorf("valid rejected: %q: %v", q, err)
		}
	}
	invalid := []string{
		"INSERT INTO rows VALUES (1)",
		"UPDATE rows SET title = 'x'",
		"DELETE FROM rows",
		"DROP TABLE rows",
		"CREATE TABLE x (id INT)",
		"ATTACH DATABASE '/tmp/x.db' AS x",
		"PRAGMA journal_mode = DELETE",
		"SELECT * FROM rows; DELETE FROM rows",
		"SELECT * FROM rows; -- second",
		"ALTER TABLE rows ADD COLUMN x TEXT",
		"BEGIN; SELECT 1; COMMIT",
	}
	for _, q := range invalid {
		if err := ValidateReadOnlySQL(q); err == nil {
			t.Errorf("forbidden accepted: %q", q)
		}
	}
}

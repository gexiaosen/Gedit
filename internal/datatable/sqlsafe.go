package datatable

import (
	"errors"
	"regexp"
	"strings"
)

// Forbidden statement keywords: any of these appearing as a statement-level
// keyword rejects the query, so the SQL CLI stays read-only and single
// statement. The check is deliberately conservative: the embedded query
// layer never sends raw SQL at all.
var sqlForbidden = []string{
	"ATTACH", "DETACH", "PRAGMA", "INSERT", "UPDATE", "DELETE", "DROP",
	"CREATE", "ALTER", "REPLACE", "TRUNCATE", "VACUUM", "GRANT", "REVOKE",
	"BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE", "SET", "USE",
	"EXEC", "EXECUTE", "CALL", "EXPORT", "IMPORT", "COPY", "LOAD", "PRAGMA",
}

var sqlWord = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// ValidateReadOnlySQL checks that stmt is a single read-only SELECT
// statement. It rejects multiple statements, non-SELECT verbs, schema and
// attachment operations, and transaction control. The returned error names
// the rejected keyword when one applies.
func ValidateReadOnlySQL(stmt string) error {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stmt), ";"))
	if trimmed == "" {
		return errors.New("SQL 语句为空")
	}
	// Multiple statements: a semicolon remains outside a trailing position.
	if strings.Contains(trimmed, ";") {
		return errors.New("只允许执行单条 SELECT 语句")
	}
	upper := strings.ToUpper(trimmed)
	words := sqlWord.FindAllString(upper, -1)
	if len(words) == 0 {
		return errors.New("无法解析 SQL 语句")
	}
	if words[0] != "SELECT" {
		return errors.New("只允许执行 SELECT 语句，收到: " + words[0])
	}
	seen := map[string]bool{}
	for _, w := range words {
		seen[w] = true
	}
	for _, bad := range sqlForbidden {
		if seen[bad] {
			return errors.New("只读查询禁止使用 " + bad)
		}
	}
	return nil
}

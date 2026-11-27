// Copyright (c) 2026 BytePlus Pte. Ltd.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.
//
// SPDX-License-Identifier: MIT

package diagnose

// InspectCheck is one named read-only diagnostic query from `inspect db`.
type InspectCheck struct {
	Name  string
	Short string
	Query string
}

// InspectChecks is the ordered set of `inspect db` diagnostics.
var InspectChecks = []InspectCheck{
	{
		Name:  "db-stats",
		Short: "Show database size and cache hit rates",
		Query: `SELECT current_database() AS database,
	pg_size_pretty(pg_database_size(current_database())) AS database_size,
	round(sum(blks_hit)::numeric / NULLIF(sum(blks_hit + blks_read), 0) * 100, 2) AS cache_hit_rate
FROM pg_stat_database
WHERE datname = current_database();`,
	},
	{
		Name:  "index-stats",
		Short: "Show index sizes and scan counts",
		Query: `SELECT schemaname, relname AS table_name, indexrelname AS index_name,
	pg_size_pretty(pg_relation_size(indexrelid)) AS index_size, idx_scan
FROM pg_stat_user_indexes ORDER BY pg_relation_size(indexrelid) DESC;`,
	},
	{
		Name:  "table-stats",
		Short: "Show table sizes and estimated row counts",
		Query: `SELECT schemaname, relname AS table_name, n_live_tup, n_dead_tup,
	pg_size_pretty(pg_total_relation_size(relid)) AS total_size
FROM pg_stat_user_tables ORDER BY pg_total_relation_size(relid) DESC;`,
	},
	{
		Name:  "role-stats",
		Short: "Show PostgreSQL roles and connection limits",
		Query: `SELECT rolname, rolsuper, rolcreaterole, rolcreatedb, rolcanlogin,
	rolconnlimit FROM pg_roles ORDER BY rolname;`,
	},
	{
		Name:  "long-running-queries",
		Short: "Show queries running longer than five minutes",
		Query: `SELECT pid, usename, datname, now() - query_start AS duration, state, query
FROM pg_stat_activity WHERE query_start IS NOT NULL
	AND now() - query_start > interval '5 minutes'
ORDER BY query_start;`,
	},
	{
		Name:  "locks",
		Short: "Show active PostgreSQL locks",
		Query: `SELECT pid, locktype, mode, relation::regclass AS relation, granted
FROM pg_locks WHERE NOT granted ORDER BY pid;`,
	},
	{
		Name:  "blocking",
		Short: "Show blocked and blocking sessions",
		Query: `SELECT blocked.pid AS blocked_pid, blocking.pid AS blocking_pid,
	blocked.query AS blocked_query, blocking.query AS blocking_query
FROM pg_stat_activity blocked
JOIN pg_locks blocked_lock ON blocked.pid = blocked_lock.pid AND NOT blocked_lock.granted
JOIN pg_locks blocking_lock ON blocking_lock.locktype = blocked_lock.locktype
	AND blocking_lock.database IS NOT DISTINCT FROM blocked_lock.database
	AND blocking_lock.relation IS NOT DISTINCT FROM blocked_lock.relation
	AND blocking_lock.granted
JOIN pg_stat_activity blocking ON blocking.pid = blocking_lock.pid
WHERE blocked.pid <> blocking.pid;`,
	},
	{
		Name:  "replication-slots",
		Short: "Show replication slots",
		Query: `SELECT slot_name, plugin, slot_type, database, active, restart_lsn,
	confirmed_flush_lsn FROM pg_replication_slots ORDER BY slot_name;`,
	},
	{
		Name:  "vacuum-stats",
		Short: "Show vacuum and analyze statistics",
		Query: `SELECT schemaname, relname AS table_name, last_vacuum, last_autovacuum,
	last_analyze, last_autoanalyze, vacuum_count, autovacuum_count
FROM pg_stat_user_tables ORDER BY relname;`,
	},
	{
		Name:  "traffic-profile",
		Short: "Show table read and write activity",
		Query: `SELECT schemaname, relname AS table_name, seq_scan, idx_scan,
	n_tup_ins, n_tup_upd, n_tup_del FROM pg_stat_user_tables
ORDER BY seq_scan + idx_scan DESC;`,
	},
	{
		Name:  "outliers",
		Short: "Show slow queries from pg_stat_statements",
		Query: `SELECT query, calls, total_exec_time, mean_exec_time, rows
FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 100;`,
	},
	{
		Name:  "calls",
		Short: "Show most frequently called queries",
		Query: `SELECT query, calls, total_exec_time, mean_exec_time, rows
FROM pg_stat_statements ORDER BY calls DESC LIMIT 100;`,
	},
	{
		Name:  "bloat",
		Short: "Show tables with dead tuples",
		Query: `SELECT schemaname, relname AS table_name, n_live_tup, n_dead_tup,
	round(n_dead_tup::numeric / NULLIF(n_live_tup + n_dead_tup, 0) * 100, 2) AS dead_tuple_pct
FROM pg_stat_user_tables WHERE n_dead_tup > 0
ORDER BY n_dead_tup DESC;`,
	},
}

// InspectCheckByName returns the named diagnostic.
func InspectCheckByName(name string) (InspectCheck, bool) {
	for _, check := range InspectChecks {
		if check.Name == name {
			return check, true
		}
	}
	return InspectCheck{}, false
}

// InspectCheckNames returns every diagnostic name in declaration order.
func InspectCheckNames() []string {
	names := make([]string, 0, len(InspectChecks))
	for _, check := range InspectChecks {
		names = append(names, check.Name)
	}
	return names
}

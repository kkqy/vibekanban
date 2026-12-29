package board

import (
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"
)

type HistoryCounts struct {
	Events       int64 `json:"events"`
	Runs         int64 `json:"runs"`
	Steps        int64 `json:"steps"`
	Logs         int64 `json:"logs"`
	Interactions int64 `json:"interactions"`
	Versions     int64 `json:"versions"`
}

type StorageStats struct {
	DatabaseBytes int64          `json:"databaseBytes"`
	WALBytes      int64          `json:"walBytes"`
	Days          int            `json:"days"`
	Records       HistoryCounts  `json:"records"`
	Eligible      HistoryCounts  `json:"eligible"`
	Removed       *HistoryCounts `json:"removed,omitempty"`
}

// 重试、子事件和原执行之间有互相引用。只选择整条链都已结束且没有近期活动的事件。
const expiredEvents = `SELECT id FROM trigger_events WHERE root_id IN (
 SELECT e.root_id FROM trigger_events e
 LEFT JOIN runs r ON r.event_id=e.id
 LEFT JOIN steps s ON s.run_id=r.id
 LEFT JOIN interactions i ON i.step_id=s.id
 LEFT JOIN run_logs l ON l.step_id=s.id
 GROUP BY e.root_id
 HAVING count(r.id)=count(r.finished_at) AND count(s.id)=count(s.finished_at)
 AND count(i.id)=count(i.answered_at)
 AND max(max(e.created_at, coalesce(r.finished_at,0), coalesce(s.finished_at,0),
             coalesce(i.answered_at,0), coalesce(l.created_at,0))) < ?1
)`

const expiredRuns = `SELECT id FROM runs WHERE event_id IN expired_events`
const expiredSteps = `SELECT id FROM steps WHERE run_id IN (` + expiredRuns + `)`

// 当前生效、最近保存、仍被保留执行引用的版本都需要继续可读。
const expiredVersions = `SELECT v.rowid FROM blueprint_versions v
 JOIN blueprints b ON b.id=v.blueprint_id
 WHERE v.created_at < ?1 AND v.version NOT IN (b.active_version,b.saved_version)
 AND (v.blueprint_id,v.version) NOT IN (
  SELECT blueprint_id,version FROM runs WHERE event_id NOT IN expired_events
 )`

func (b *Board) Storage(days int) (StorageStats, error) {
	stats := StorageStats{Days: days}
	if days < 0 {
		return stats, errors.New("保留天数不能为负数")
	}
	path := filepath.Join(b.dataDir, "board.db")
	file, err := os.Stat(path)
	if err != nil {
		return stats, err
	}
	stats.DatabaseBytes = file.Size()
	if wal, err := os.Stat(path + "-wal"); err == nil {
		stats.WALBytes = wal.Size()
	} else if !errors.Is(err, os.ErrNotExist) {
		return stats, err
	}
	r := &stats.Records
	err = b.db.QueryRow(`SELECT (SELECT count(*) FROM trigger_events), (SELECT count(*) FROM runs),
	 (SELECT count(*) FROM steps), (SELECT count(*) FROM run_logs),
	 (SELECT count(*) FROM interactions), (SELECT count(*) FROM blueprint_versions)`).
		Scan(&r.Events, &r.Runs, &r.Steps, &r.Logs, &r.Interactions, &r.Versions)
	if err != nil || days == 0 {
		return stats, err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).UnixMilli()
	e := &stats.Eligible
	err = b.db.QueryRow(`WITH expired_events AS (`+expiredEvents+`), expired_steps AS (`+expiredSteps+`)
	 SELECT (SELECT count(*) FROM expired_events), (SELECT count(*) FROM (`+expiredRuns+`)),
	 (SELECT count(*) FROM expired_steps), (SELECT count(*) FROM run_logs WHERE step_id IN expired_steps),
	 (SELECT count(*) FROM interactions WHERE step_id IN expired_steps), (SELECT count(*) FROM (`+expiredVersions+`))`, cutoff).
		Scan(&e.Events, &e.Runs, &e.Steps, &e.Logs, &e.Interactions, &e.Versions)
	return stats, err
}

func (b *Board) cleanHistory(days int) (HistoryCounts, error) {
	var removed HistoryCounts
	if days < 1 {
		return removed, errors.New("清理历史时请填写大于零的保留天数")
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).UnixMilli()
	err := b.update(func(tx *sql.Tx) error {
		// 在同一事务固定待清理的事件集合。父步骤与子事件之间的外键在提交时检查。
		if _, err := tx.Exec("PRAGMA defer_foreign_keys=ON"); err != nil {
			return err
		}
		if _, err := tx.Exec("CREATE TEMP TABLE expired_events AS "+expiredEvents, cutoff); err != nil {
			return err
		}
		for _, op := range []struct {
			sql   string
			count *int64
			args  []any
		}{
			{"DELETE FROM run_logs WHERE step_id IN (" + expiredSteps + ")", &removed.Logs, nil},
			{"DELETE FROM interactions WHERE step_id IN (" + expiredSteps + ")", &removed.Interactions, nil},
			{"DELETE FROM steps WHERE run_id IN (" + expiredRuns + ")", &removed.Steps, nil},
			{"DELETE FROM run_tasks WHERE run_id IN (" + expiredRuns + ")", nil, nil},
			{"DELETE FROM runs WHERE event_id IN expired_events", &removed.Runs, nil},
			{"DELETE FROM trigger_events WHERE id IN expired_events", &removed.Events, nil},
			{"DELETE FROM blueprint_versions WHERE rowid IN (" + expiredVersions + ")", &removed.Versions, []any{cutoff}},
		} {
			result, err := tx.Exec(op.sql, op.args...)
			if err != nil {
				return err
			}
			if op.count != nil {
				*op.count, err = result.RowsAffected()
				if err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec("DROP TABLE expired_events")
		return err
	})
	return removed, err
}

func (b *Board) CleanHistory(days int) (StorageStats, error) {
	removed, err := b.cleanHistory(days)
	if err != nil {
		return StorageStats{}, err
	}
	stats, err := b.Storage(days)
	stats.Removed = &removed
	return stats, err
}

func (b *Board) autoCleanHistory() {
	if days := b.settings.Load().RetentionDays; days > 0 {
		if _, err := b.cleanHistory(days); err != nil {
			log.Printf("自动清理历史失败 %v", err)
		}
	}
}

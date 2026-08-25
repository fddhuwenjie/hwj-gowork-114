package store

import (
	"context"
	"database/sql"
	"fmt"
)

// schema 为全量建表语句，与 docs/03-data-model.md 对应。
const schema = `
CREATE TABLE IF NOT EXISTS pipe_segment (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  material TEXT NOT NULL,
  diameter_mm INTEGER NOT NULL,
  pressure_level TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'in_service',
  region TEXT NOT NULL DEFAULT '',
  start_lng REAL NOT NULL,
  start_lat REAL NOT NULL,
  end_lng REAL NOT NULL,
  end_lat REAL NOT NULL,
  length_m REAL NOT NULL DEFAULT 0,
  buried_depth_m REAL NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS valve (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  segment_id INTEGER NOT NULL REFERENCES pipe_segment(id),
  adjacent_segment_id INTEGER REFERENCES pipe_segment(id),
  name TEXT NOT NULL,
  valve_type TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'open',
  position_desc TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_valve_segment ON valve(segment_id);
CREATE TABLE IF NOT EXISTS regulator_station (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  inlet_pressure TEXT NOT NULL,
  outlet_pressure TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'running',
  address TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS pipeline_archive (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  archive_no TEXT NOT NULL UNIQUE,
  segment_id INTEGER NOT NULL REFERENCES pipe_segment(id),
  survey_date TEXT NOT NULL,
  drawing_ref TEXT NOT NULL DEFAULT '',
  depth_profile TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_archive_segment ON pipeline_archive(segment_id);
CREATE TABLE IF NOT EXISTS construction_project (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  contractor TEXT NOT NULL,
  address TEXT NOT NULL DEFAULT '',
  lng REAL NOT NULL,
  lat REAL NOT NULL,
  radius_m REAL NOT NULL,
  risk_level TEXT NOT NULL DEFAULT 'medium',
  status TEXT NOT NULL DEFAULT 'draft',
  start_at TEXT NOT NULL,
  end_at TEXT NOT NULL,
  protection_plan_id INTEGER REFERENCES protection_plan(id),
  rule_version_id INTEGER REFERENCES protection_rule_version(id),
  impact_frozen INTEGER NOT NULL DEFAULT 0,
  due_notified INTEGER NOT NULL DEFAULT 0,
  valve_reset_by TEXT NOT NULL DEFAULT '',
  valve_reset_at TEXT,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_project_status ON construction_project(status, id);
CREATE TABLE IF NOT EXISTS impact_scope (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  segment_id INTEGER NOT NULL REFERENCES pipe_segment(id),
  distance_m REAL NOT NULL,
  impact_level TEXT NOT NULL,
  frozen INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  UNIQUE(project_id, segment_id)
);
CREATE INDEX IF NOT EXISTS idx_impact_project ON impact_scope(project_id, id);
CREATE INDEX IF NOT EXISTS idx_impact_segment ON impact_scope(segment_id);
CREATE TABLE IF NOT EXISTS protection_plan (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS protection_rule_version (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  plan_id INTEGER NOT NULL REFERENCES protection_plan(id),
  version_no INTEGER NOT NULL,
  measures_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft',
  activated_at TEXT,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(plan_id, version_no)
);
CREATE TABLE IF NOT EXISTS project_protection_measure (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  name TEXT NOT NULL,
  required INTEGER NOT NULL DEFAULT 1,
  done INTEGER NOT NULL DEFAULT 0,
  done_by TEXT NOT NULL DEFAULT '',
  done_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE(project_id, name)
);
CREATE INDEX IF NOT EXISTS idx_measure_project ON project_protection_measure(project_id, id);
CREATE TABLE IF NOT EXISTS monitor_point (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  segment_id INTEGER NOT NULL REFERENCES pipe_segment(id),
  point_type TEXT NOT NULL,
  location_desc TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'active',
  effective_from TEXT NOT NULL,
  effective_to TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_monitor_project ON monitor_point(project_id, id);
CREATE TABLE IF NOT EXISTS gas_reading (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  point_id INTEGER NOT NULL REFERENCES monitor_point(id),
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  gas_ppm REAL NOT NULL,
  oxygen_pct REAL NOT NULL,
  status TEXT NOT NULL,
  measured_at TEXT NOT NULL,
  received_at TEXT NOT NULL,
  is_late INTEGER NOT NULL DEFAULT 0,
  idem_key TEXT UNIQUE,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_reading_point ON gas_reading(point_id, measured_at);
CREATE INDEX IF NOT EXISTS idx_reading_project ON gas_reading(project_id, id);
CREATE TABLE IF NOT EXISTS outage_window (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  segment_id INTEGER NOT NULL REFERENCES pipe_segment(id),
  planned_start TEXT NOT NULL,
  planned_end TEXT NOT NULL,
  actual_start TEXT,
  actual_end TEXT,
  status TEXT NOT NULL DEFAULT 'planned',
  approved_by TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_outage_segment ON outage_window(segment_id, status);
CREATE INDEX IF NOT EXISTS idx_outage_project ON outage_window(project_id, id);
CREATE TABLE IF NOT EXISTS site_briefing (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  briefed_by TEXT NOT NULL,
  content TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'drafted',
  confirmed_by TEXT NOT NULL DEFAULT '',
  confirm_idem_key TEXT UNIQUE,
  confirmed_at TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_briefing_project ON site_briefing(project_id, id);
CREATE TABLE IF NOT EXISTS incident (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  monitor_point_id INTEGER REFERENCES monitor_point(id),
  segment_id INTEGER REFERENCES pipe_segment(id),
  incident_type TEXT NOT NULL,
  level TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open',
  description TEXT NOT NULL,
  occurred_at TEXT NOT NULL,
  escalated INTEGER NOT NULL DEFAULT 0,
  resolved_by TEXT NOT NULL DEFAULT '',
  resolved_at TEXT,
  resolution TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_incident_project ON incident(project_id, id);
CREATE INDEX IF NOT EXISTS idx_incident_status ON incident(status, incident_type);
CREATE TABLE IF NOT EXISTS pressure_test (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  segment_ids_json TEXT NOT NULL,
  test_pressure_mpa REAL NOT NULL,
  duration_min INTEGER NOT NULL,
  medium TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL,
  tested_by TEXT NOT NULL,
  tested_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  reviewed_by TEXT NOT NULL DEFAULT '',
  reviewed_at TEXT,
  review_note TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_pressure_project ON pressure_test(project_id, id);
CREATE TABLE IF NOT EXISTS restore_permit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES construction_project(id),
  applicant TEXT NOT NULL,
  reviewer TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'reviewing',
  preconditions_json TEXT NOT NULL DEFAULT '[]',
  review_note TEXT NOT NULL DEFAULT '',
  reviewed_at TEXT,
  issued_by TEXT NOT NULL DEFAULT '',
  issued_at TEXT,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_permit_project ON restore_permit(project_id, id);
CREATE TABLE IF NOT EXISTS state_snapshot (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  entity_type TEXT NOT NULL,
  entity_id INTEGER NOT NULL,
  project_id INTEGER,
  trigger TEXT NOT NULL,
  snapshot_json TEXT NOT NULL,
  taken_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_snapshot_entity ON state_snapshot(entity_type, entity_id, id);
CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor TEXT NOT NULL,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id INTEGER NOT NULL,
  detail_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_log(entity_type, entity_id, id);
CREATE TABLE IF NOT EXISTS idempotency_key (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  scope TEXT NOT NULL,
  idem_key TEXT NOT NULL,
  entity_type TEXT NOT NULL DEFAULT '',
  entity_id INTEGER NOT NULL DEFAULT 0,
  response_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  UNIQUE(scope, idem_key)
);
CREATE TABLE IF NOT EXISTS job (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_type TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  run_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  attempts INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 5,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_job_due ON job(status, run_at);
`

// Migrate 应用全量建表语句（幂等）。
func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("store: 迁移失败: %w", err)
	}
	return nil
}

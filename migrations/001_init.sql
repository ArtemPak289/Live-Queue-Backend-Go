BEGIN;

CREATE TYPE master_status AS ENUM ('active','busy','break');
CREATE TYPE queue_status AS ENUM ('waiting','called','in_progress','completed','rejected','no_show');

CREATE TABLE branches (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  address TEXT NOT NULL,
  working_hours TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE masters (
  id BIGSERIAL PRIMARY KEY,
  branch_id BIGINT NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  status master_status NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE clients (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  phone TEXT NOT NULL UNIQUE,
  last_visit_date TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE queue_entries (
  id BIGSERIAL PRIMARY KEY,
  branch_id BIGINT NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  master_id BIGINT NOT NULL REFERENCES masters(id) ON DELETE CASCADE,
  client_id BIGINT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  status queue_status NOT NULL DEFAULT 'waiting',
  position INT NOT NULL,
  swapped_count INT NOT NULL DEFAULT 0,
  service_duration_min INT NOT NULL,
  estimated_wait_time_min INT NOT NULL,
  called_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX ux_queue_active_position
  ON queue_entries(master_id, position)
  WHERE status IN ('waiting','called','in_progress');

CREATE INDEX idx_queue_master_status_position
  ON queue_entries(master_id, status, position);

CREATE INDEX idx_queue_branch_status
  ON queue_entries(branch_id, status);

CREATE TABLE payments (
  id BIGSERIAL PRIMARY KEY,
  queue_entry_id BIGINT NOT NULL UNIQUE REFERENCES queue_entries(id) ON DELETE CASCADE,
  amount NUMERIC(10,2) NOT NULL,
  method TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE master_actions (
  id BIGSERIAL PRIMARY KEY,
  master_id BIGINT NOT NULL REFERENCES masters(id) ON DELETE CASCADE,
  queue_entry_id BIGINT REFERENCES queue_entries(id) ON DELETE SET NULL,
  action_type TEXT NOT NULL,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMIT;

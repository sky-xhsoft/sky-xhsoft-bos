package store

const createMigrationTableSQL = `
CREATE TABLE IF NOT EXISTS %s (
    name text PRIMARY KEY,
    sha256 text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
)`

const seedAdminSQL = `
INSERT INTO xhsky_user(id, username, password_hash, display_name)
VALUES (1, 'admin', $1, '系统管理员')
ON CONFLICT DO NOTHING`

const installAdminAccessSQL = `
INSERT INTO xhsky_group_user(user_id,group_id) VALUES(1,1);
INSERT INTO b_security_admin(user_id) VALUES(1)`

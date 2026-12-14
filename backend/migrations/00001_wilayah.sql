-- +goose Up
CREATE TABLE m_territories (
  id_territory bigserial PRIMARY KEY,
  name text NOT NULL UNIQUE
);
CREATE TABLE m_branches (
  id_branch bigserial PRIMARY KEY,
  id_territory bigint NOT NULL REFERENCES m_territories ON DELETE RESTRICT,
  name text NOT NULL,
  UNIQUE (id_territory, name)
);
CREATE TABLE m_clusters (
  id_cluster bigserial PRIMARY KEY,
  id_branch bigint NOT NULL REFERENCES m_branches ON DELETE RESTRICT,
  name text NOT NULL,
  UNIQUE (id_branch, name)
);
CREATE TABLE m_cities (
  id_city bigserial PRIMARY KEY,
  id_cluster bigint NOT NULL REFERENCES m_clusters ON DELETE RESTRICT,
  name text NOT NULL,
  UNIQUE (id_cluster, name)
);

-- +goose Down
DROP TABLE m_cities;
DROP TABLE m_clusters;
DROP TABLE m_branches;
DROP TABLE m_territories;

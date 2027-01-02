-- Schema-only mirror of the per-transaction staging table for sqlc.
CREATE TABLE pg_temp.directory_input (
 kind text NOT NULL,k text NOT NULL,label text NOT NULL,code text NOT NULL,term text NOT NULL,course text NOT NULL,class text NOT NULL,teacher text NOT NULL,
 department text NOT NULL,category text NOT NULL,nature text NOT NULL,sport text NOT NULL,ord int NOT NULL,starts text NOT NULL,ends text NOT NULL,day smallint NOT NULL,
 first_period smallint NOT NULL,last_period smallint NOT NULL,weeks smallint[],location text NOT NULL,short_code text NOT NULL,
 target uuid,PRIMARY KEY(kind,k)
);

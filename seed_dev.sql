-- DEVELOPMENT ONLY. Remove before deployment.
INSERT INTO users(username,password_hash,role,department)
SELECT u, crypt('DevOnly#2026',gen_salt('bf',12)), r, d FROM (VALUES
 ('admin','admin',''),('clerk','clerk',''),('officer','sha_officer',''),
 ('ward','ward','Medical'),('manager','management','')) AS x(u,r,d)
ON CONFLICT (username) DO NOTHING;

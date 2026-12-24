-- DEVELOPMENT ONLY. Remove before deployment.
INSERT INTO users(username,password_hash,role) VALUES
 ('clerk',crypt('DevOnly#2026',gen_salt('bf',12)),'clerk'),
 ('officer',crypt('DevOnly#2026',gen_salt('bf',12)),'sha_officer');

-- 回滚初始迁移：按依赖的反方向删表。只在本地开发需要重来时使用，生产环境不要执行。
DROP TABLE IF EXISTS subscribe_credits;
DROP TABLE IF EXISTS reminders;
DROP TABLE IF EXISTS record_photos;
DROP TABLE IF EXISTS health_records;
DROP TABLE IF EXISTS pets;
DROP TABLE IF EXISTS household_invites;
DROP TABLE IF EXISTS household_members;
DROP TABLE IF EXISTS households;
DROP TABLE IF EXISTS users;

-- 回滚：去掉唯一索引和生成列。up 第 1 步改过的名字不会改回去。
ALTER TABLE pets
  DROP INDEX uk_pets_active_name,
  DROP COLUMN active_name;

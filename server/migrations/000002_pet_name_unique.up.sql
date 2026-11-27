-- 同一个家庭里，没归档的猫不能重名：首页头像、记录页的切换条、提醒推送里都只显示名字，重名就分不清是哪只。
-- 已归档的猫不算：以前的猫叫「福仔」，新来的猫也可以叫「福仔」。
--
-- MySQL 没有「带条件的唯一索引」，这里用生成列模拟：active_name 在没归档时等于 name，归档后是 NULL。
-- 唯一索引里多个 NULL 不算重复，所以只有没归档的猫之间会冲突。
-- 名字比较跟着表的排序规则 utf8mb4_0900_ai_ci：不分大小写和重音，「Mimi」和「mimi」算重名。

-- 1. 先把已有的重名改掉，否则第 2 步建唯一索引会失败。
--    每组重名保留最早建的那只（id 最小），其余的在名字后面加「-id」，比如「福仔-7」。
--    名字最长 20 个字，先截到 12 个字，给「-id」留出位置。
--    子查询带 GROUP BY，MySQL 会先把结果算好存成临时表，所以 UPDATE 同一张表时可以引用它。
UPDATE pets p
JOIN (
  SELECT household_id, name, MIN(id) AS keep_id
  FROM pets
  WHERE archived_at IS NULL
  GROUP BY household_id, name
  HAVING COUNT(*) > 1
) dup ON dup.household_id = p.household_id AND dup.name = p.name
SET p.name = CONCAT(LEFT(p.name, 12), '-', p.id),
    p.updated_at = UTC_TIMESTAMP(3)
WHERE p.archived_at IS NULL AND p.id <> dup.keep_id;

-- 2. 生成列 + 唯一索引。VIRTUAL 表示这一列不占存储，读的时候现算；唯一索引里存的是算好的值。
--    GORM 的 model.Pet 里没有这个字段，所以业务代码不会去写它。
ALTER TABLE pets
  ADD COLUMN active_name VARCHAR(20) GENERATED ALWAYS AS (IF(archived_at IS NULL, name, NULL)) VIRTUAL
    COMMENT '没归档时等于 name，归档后为 NULL，只用来做唯一索引',
  ADD UNIQUE KEY uk_pets_active_name (household_id, active_name);

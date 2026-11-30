-- 站内消息：每天 9 点生成的提醒到期消息，以及家人动态（家人记了一笔、完成或取消了提醒）。
-- 只有打开小程序时才看得到，不受订阅消息次数的限制。
-- 每个收件人一行：同一件事要告诉 3 个家人就写 3 行，各自记自己的已读状态。
CREATE TABLE messages (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id  BIGINT UNSIGNED NOT NULL,
  user_id       BIGINT UNSIGNED NOT NULL COMMENT '收消息的人',
  kind          ENUM('reminder_due','record_created','reminder_done','reminder_cancelled') NOT NULL,
  type          ENUM('vaccine','deworm_internal','deworm_external','checkup','visit','weight','other') NOT NULL COMMENT '记录或提醒的类型，前端按它显示图标',
  pet_id        BIGINT UNSIGNED NOT NULL,
  reminder_id   BIGINT UNSIGNED NULL,
  record_id     BIGINT UNSIGNED NULL COMMENT '记录被删除后置空',
  content       VARCHAR(200)    NOT NULL COMMENT '生成时拼好的一句话，比如：妈妈给福仔记了一笔「体内驱虫」',
  read_at       DATETIME(3)     NULL,
  created_at    DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  -- 消息列表按「收件人 + 家庭」查、按 id 倒序翻页，未读数也走这个索引
  KEY idx_messages_user (user_id, household_id, id),
  KEY idx_messages_household (household_id),
  -- 每日任务按创建时间清理半年前的消息
  KEY idx_messages_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='站内消息';

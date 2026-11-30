-- 喵管家初始表结构。
-- 约定：
--   1. DATETIME 一律存 UTC；DATE 是北京时间的日历日期（生日、记录日期、提醒日期）。
--   2. 不建外键（国内常见规范），关联完整性由业务代码在事务里维护。
--   3. 体重用克、金额用分，都存整数，避免浮点误差。
--   4. 使用 utf8mb4_unicode_520_ci，兼容 MySQL 5.7/8.0，同时能区分不同的 emoji。

CREATE TABLE users (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  openid      VARCHAR(64)     NOT NULL COMMENT '微信 openid，由云托管注入',
  created_at  DATETIME(3)     NOT NULL,
  updated_at  DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_users_openid (openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='用户';

CREATE TABLE households (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name           VARCHAR(32)     NOT NULL COMMENT '家庭名，默认「我的家」',
  owner_user_id  BIGINT UNSIGNED NOT NULL COMMENT '家庭主人',
  created_at     DATETIME(3)     NOT NULL,
  updated_at     DATETIME(3)     NOT NULL,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='家庭';

CREATE TABLE household_members (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id  BIGINT UNSIGNED NOT NULL,
  user_id       BIGINT UNSIGNED NOT NULL,
  role          ENUM('owner','member') NOT NULL,
  display_name  VARCHAR(16)     NOT NULL DEFAULT '' COMMENT '在家里的称呼，如「爸爸」',
  joined_at     DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_members_user (user_id) COMMENT '第一阶段一个人只属于一个家庭',
  KEY idx_members_household (household_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='家庭成员';

CREATE TABLE household_invites (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id  BIGINT UNSIGNED NOT NULL,
  token         CHAR(32)        NOT NULL COMMENT 'crypto/rand 生成的 16 字节，十六进制',
  created_by    BIGINT UNSIGNED NOT NULL,
  expires_at    DATETIME(3)     NOT NULL,
  used_by       BIGINT UNSIGNED NULL,
  used_at       DATETIME(3)     NULL,
  created_at    DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_invites_token (token),
  -- 删除家庭时按 household_id 删邀请。没有索引的话 DELETE 会扫全表、锁住每一行，并发时容易互相等待
  KEY idx_invites_household (household_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='家庭邀请';

CREATE TABLE pets (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id    BIGINT UNSIGNED NOT NULL,
  name            VARCHAR(20)     NOT NULL,
  avatar_file_id  VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '云存储 fileID',
  breed           VARCHAR(32)     NOT NULL DEFAULT '',
  gender          ENUM('male','female','unknown') NOT NULL DEFAULT 'unknown',
  birthday        DATE            NULL,
  neutered        TINYINT(1)      NOT NULL DEFAULT 0,
  note            VARCHAR(500)    NOT NULL DEFAULT '',
  archived_at     DATETIME(3)     NULL COMMENT '去喵星或送养后归档，记录保留',
  created_at      DATETIME(3)     NOT NULL,
  updated_at      DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  KEY idx_pets_household (household_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='猫咪档案';

CREATE TABLE health_records (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id  BIGINT UNSIGNED NOT NULL COMMENT '冗余一份，鉴权时一条 WHERE 就能限定家庭',
  pet_id        BIGINT UNSIGNED NOT NULL,
  type          ENUM('vaccine','deworm_internal','deworm_external','checkup','visit','weight','other') NOT NULL,
  occurred_on   DATE            NOT NULL,
  title         VARCHAR(50)     NOT NULL DEFAULT '',
  weight_grams  INT UNSIGNED    NULL,
  cost_cents    INT UNSIGNED    NULL,
  hospital      VARCHAR(50)     NOT NULL DEFAULT '',
  note          VARCHAR(1000)   NOT NULL DEFAULT '',
  created_by    BIGINT UNSIGNED NOT NULL,
  created_at    DATETIME(3)     NOT NULL,
  updated_at    DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  KEY idx_records_pet_date (pet_id, occurred_on, id),
  KEY idx_records_household (household_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='健康记录';

CREATE TABLE record_photos (
  id          BIGINT UNSIGNED  NOT NULL AUTO_INCREMENT,
  record_id   BIGINT UNSIGNED  NOT NULL,
  file_id     VARCHAR(255)     NOT NULL COMMENT 'cloud:// 开头的云存储 fileID',
  sort        TINYINT UNSIGNED NOT NULL COMMENT '照片顺序，从 0 开始',
  created_at  DATETIME(3)      NOT NULL,
  PRIMARY KEY (id),
  KEY idx_photos_record (record_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='记录照片';

CREATE TABLE reminders (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  household_id      BIGINT UNSIGNED NOT NULL,
  pet_id            BIGINT UNSIGNED NOT NULL,
  type              ENUM('vaccine','deworm_internal','deworm_external','checkup','visit','weight','other') NOT NULL,
  title             VARCHAR(50)     NOT NULL,
  due_on            DATE            NOT NULL,
  status            ENUM('pending','done','cancelled') NOT NULL DEFAULT 'pending',
  source_record_id  BIGINT UNSIGNED NULL COMMENT '由哪条记录生成',
  done_record_id    BIGINT UNSIGNED NULL COMMENT '完成时新建的记录',
  notified_at       DATETIME(3)     NULL COMMENT '推送已处理的时间；改日期时清空',
  created_by        BIGINT UNSIGNED NOT NULL,
  created_at        DATETIME(3)     NOT NULL,
  updated_at        DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  KEY idx_reminders_due (status, due_on),
  KEY idx_reminders_household (household_id, status, due_on)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='提醒';

CREATE TABLE subscribe_credits (
  user_id      BIGINT UNSIGNED NOT NULL,
  template_id  VARCHAR(64)     NOT NULL,
  remaining    INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '用户每授权一次 +1，每发一条 -1',
  updated_at   DATETIME(3)     NOT NULL,
  PRIMARY KEY (user_id, template_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='订阅消息发送额度';

-- 街道上的猫：全局共享，所有用户都能看到
CREATE TABLE street_cats (
    id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id      BIGINT UNSIGNED NOT NULL COMMENT '记录者',
    nickname     VARCHAR(50)     NOT NULL DEFAULT '' COMMENT '昵称（可选）',
    location     VARCHAR(200)    NOT NULL COMMENT '发现地点',
    found_date   DATE            NOT NULL COMMENT '发现日期',
    description  TEXT            COMMENT '特征描述',
    photo        VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '照片URL',
    created_at   DATETIME(3)     NOT NULL,
    updated_at   DATETIME(3)     NOT NULL,
    PRIMARY KEY (id),
    INDEX idx_created (created_at DESC),
    INDEX idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci COMMENT='街道上的猫（全局共享）';

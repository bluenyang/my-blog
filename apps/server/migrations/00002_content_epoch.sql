-- +goose Up
-- DB를 새로 만들면 content_version이 처음부터 다시 는다. 예전 응답과 헷갈리지 않도록 함께 쓴다.
-- 백업을 되돌려도 버전이 뒤로 가므로 그때는 새 값으로 바꾼다.
ALTER TABLE blogs ADD COLUMN content_epoch uuid NOT NULL DEFAULT gen_random_uuid();

-- +goose Down
ALTER TABLE blogs DROP COLUMN content_epoch;

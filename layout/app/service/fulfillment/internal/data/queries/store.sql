-- name: GetStore :one
-- 后台查询第一个参数必须是 scope（ADR-0027）：scope 外与不存在返回同一结果。
SELECT store_id, city_id, name, status, status_reason, expected_resume_at
FROM stores
WHERE store_id = ANY(sqlc.arg(scope_store_ids)::text[])
  AND store_id = sqlc.arg(store_id);
